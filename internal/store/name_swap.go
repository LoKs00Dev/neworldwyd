package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Pedras da Troca (ItemList 774/775, pos 8192 = Equip[13]): with the Maior
// equipped on one character of the account and the Menor on another, the two
// characters swap names the next time the selection list is read (relog or
// back to character selection). Both stones are consumed. The local legacy
// source has no handler for them; the rule follows the server's in-game guide.
//
// The swap always happens, even when it leaves two characters of the same
// account with the same name in one tier (user rule, 29/11): migration 0035
// keeps names unique per tier only ACROSS accounts.
const (
	pedraTrocaMaior     = 774
	pedraTrocaMenor     = 775
	pedraTrocaEquipSlot = 13
)

// swapNamesByStones applies a pending Pedra da Troca swap for accountID in one
// transaction. It reports whether a swap happened. Anything but exactly one
// Maior and one Menor on two different characters is left alone.
func (s *Store) swapNamesByStones(ctx context.Context, accountID int64) (bool, error) {
	swapped := false
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT c.id, c.name, i.item_index
			  FROM item i JOIN character c ON c.id = i.character_id
			 WHERE c.account_id = $1 AND i.owner_kind = 'char_equip' AND i.slot = $2
			   AND i.item_index IN ($3, $4)
			   FOR UPDATE OF c`, accountID, pedraTrocaEquipSlot, pedraTrocaMaior, pedraTrocaMenor)
		if err != nil {
			return fmt.Errorf("store: name swap: find stones: %w", err)
		}
		type holder struct {
			id   int64
			name string
		}
		var maior, menor []holder
		for rows.Next() {
			var h holder
			var idx int16
			if err := rows.Scan(&h.id, &h.name, &idx); err != nil {
				rows.Close()
				return fmt.Errorf("store: name swap: scan: %w", err)
			}
			if idx == pedraTrocaMaior {
				maior = append(maior, h)
			} else {
				menor = append(menor, h)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: name swap: find stones: %w", err)
		}
		if len(maior) != 1 || len(menor) != 1 || maior[0].id == menor[0].id {
			return nil
		}
		a, b := maior[0], menor[0]
		// Both names already belong to this account, so no other account can
		// clash, and same-account duplicates are allowed: two plain updates.
		for _, h := range []holder{{id: a.id, name: b.name}, {id: b.id, name: a.name}} {
			if _, err := tx.Exec(ctx, `UPDATE character SET name=$2 WHERE id=$1`, h.id, h.name); err != nil {
				return fmt.Errorf("store: name swap: rename %d: %w", h.id, err)
			}
			if _, err := tx.Exec(ctx, `UPDATE guild_member SET name=$2, updated_at=now() WHERE character_id=$1`, h.id, h.name); err != nil {
				return fmt.Errorf("store: name swap: guild member: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM item WHERE owner_kind = 'char_equip' AND slot = $1
			   AND character_id IN ($2, $3) AND item_index IN ($4, $5)`,
			pedraTrocaEquipSlot, a.id, b.id, pedraTrocaMaior, pedraTrocaMenor); err != nil {
			return fmt.Errorf("store: name swap: consume stones: %w", err)
		}
		swapped = true
		return nil
	})
	return swapped, err
}
