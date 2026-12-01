package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LoKs00Dev/neworldwyd/internal/domain"
)

// ErrInvalidDonateAmount rejects a zero amount.
var ErrInvalidDonateAmount = errors.New("store: donate amount must not be zero")

// RedeemDonateItem commits an in-game donate item (Cosmo Energia, EF_VOLATILE
// 184) into the account wallet: the character's equip/carry rows are rewritten
// with the item already consumed and account.donate_balance is credited in the
// same transaction, so a crash can neither keep the item and the credit nor
// lose both. A negative amount is an NPC donate-shop purchase: the bought item
// is written and the wallet debited, or ErrInsufficientDonate. Returns the new
// balance, or ErrNotFound when the character slot does not exist. On any error
// nothing is written.
func (s *Store) RedeemDonateItem(ctx context.Context, accountID int64, ch domain.Character, amount int32) (int32, error) {
	if amount == 0 {
		return 0, ErrInvalidDonateAmount
	}
	var newBal int32
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var characterID int64
		err := tx.QueryRow(ctx, `SELECT id FROM character WHERE account_id=$1 AND slot=$2 FOR UPDATE`, accountID, ch.Slot).Scan(&characterID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: redeem donate: lock character: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM item WHERE character_id=$1 AND owner_kind IN ('char_equip','char_carry')`, characterID); err != nil {
			return fmt.Errorf("store: redeem donate: clear items: %w", err)
		}
		for _, it := range ch.Equip {
			if err := insertItem(ctx, tx, "char_equip", nil, &characterID, it); err != nil {
				return err
			}
		}
		for _, it := range ch.Carry {
			if err := insertItem(ctx, tx, "char_carry", nil, &characterID, it); err != nil {
				return err
			}
		}
		err = tx.QueryRow(ctx,
			`UPDATE account SET donate_balance = donate_balance + $2
			 WHERE id = $1 AND donate_balance + $2 >= 0 RETURNING donate_balance`,
			accountID, amount).Scan(&newBal)
		if errors.Is(err, pgx.ErrNoRows) {
			if amount < 0 {
				return ErrInsufficientDonate
			}
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: redeem donate: credit a=%d: %w", accountID, err)
		}
		action, reason := "redeem_item", "ingame_item"
		if amount < 0 {
			action, reason = "npc_purchase", "npc_shop"
		}
		after, _ := json.Marshal(map[string]any{
			"account_id": accountID, "slot": ch.Slot, "amount": amount, "balance": newBal, "reason": reason,
		})
		return donateAudit(ctx, tx, nil, accountID, action, nil, after)
	})
	return newBal, err
}
