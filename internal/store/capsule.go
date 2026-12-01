package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LoKs00Dev/neworldwyd/internal/domain"
)

// Selo das Almas (DBSrv/CFileDB.cpp:1649-1950). The sealed item is 3443 with the
// capsule id split over two EF 59 pairs (hi, lo).
const (
	capsuleSealItem  = 3443
	capsuleIDEffect  = 59
	capsuleKeepCarry = 60 // OutCapsule clears Carry[0..MAX_CARRY-4)
	capsuleLastEquip = 15 // ... and Equip[1..MAX_EQUIP-2]
	maxAccountSlots  = 4
)

var (
	// ErrCapsuleNoSlot: the account has no empty character slot
	// (_MSG_DBCNFCapsuleCharacterFail).
	ErrCapsuleNoSlot = errors.New("store: no free character slot for capsule")
	// ErrCapsuleName: the new name is taken (_MSG_DBCNFCapsuleCharacterFail2).
	ErrCapsuleName = errors.New("store: capsule character name unavailable")
)

// PutInCapsule seals the character in ch.Slot: it saves ch (the caller already
// consumed the empty seal), snapshots the saved row, deletes the character and
// enqueues the sealed item 3443 into the account's delivery mailbox — all in one
// transaction. Returns the capsule id.
func (s *Store) PutInCapsule(ctx context.Context, accountID int64, ch domain.Character) (int32, error) {
	var id int32
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if err := saveCharacterTx(ctx, tx, accountID, ch); err != nil {
			return err
		}
		snap, err := loadCharacter(ctx, tx, accountID, ch.Slot)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(snap)
		if err != nil {
			return fmt.Errorf("store: capsule: marshal snapshot: %w", err)
		}
		if err := tx.QueryRow(ctx,
			`INSERT INTO capsule (source_account_id, snapshot) VALUES ($1, $2) RETURNING id`,
			accountID, raw).Scan(&id); err != nil {
			return fmt.Errorf("store: capsule: insert: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM character WHERE account_id=$1 AND slot=$2`, accountID, ch.Slot); err != nil {
			return fmt.Errorf("store: capsule: delete character: %w", err)
		}
		payload, err := json.Marshal(itemPayload{
			ItemIndex: capsuleSealItem,
			Eff1:      capsuleIDEffect, EffV1: uint8(id / 256),
			Eff2: capsuleIDEffect, EffV2: uint8(id % 256),
		})
		if err != nil {
			return fmt.Errorf("store: capsule: marshal delivery: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO delivery_queue (account_id, kind, payload, source) VALUES ($1, 'item', $2, $3)`,
			accountID, payload, fmt.Sprintf("capsule:%d", id)); err != nil {
			return fmt.Errorf("store: capsule: enqueue seal: %w", err)
		}
		return nil
	})
	return id, err
}

// CapsuleSnapshot returns the sealed character of a capsule, or ErrNotFound.
func (s *Store) CapsuleSnapshot(ctx context.Context, id int32) (domain.Character, error) {
	return capsuleSnapshot(ctx, s.pool, id, "")
}

func capsuleSnapshot(ctx context.Context, q charQuerier, id int32, lock string) (domain.Character, error) {
	var raw []byte
	err := q.QueryRow(ctx, `SELECT snapshot FROM capsule WHERE id=$1`+lock, id).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Character{}, ErrNotFound
	}
	if err != nil {
		return domain.Character{}, fmt.Errorf("store: capsule %d: %w", id, err)
	}
	var ch domain.Character
	if err := json.Unmarshal(raw, &ch); err != nil {
		return domain.Character{}, fmt.Errorf("store: capsule %d: decode: %w", id, err)
	}
	return ch, nil
}

// OutCapsule restores capsule id as a new character named name in the account's
// first empty slot. caller is the character holding the seal, saved with the seal
// already consumed, in the same transaction; the capsule row is deleted. Like the
// legacy it drops Equip[1..14], Carry[0..59], gold, guild and affects, and resets
// the hotbar. Returns the new slot, ErrNotFound (no capsule), ErrCapsuleNoSlot or
// ErrCapsuleName.
func (s *Store) OutCapsule(ctx context.Context, accountID int64, caller domain.Character, id int32, name string) (int, error) {
	slot := -1
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		snap, err := capsuleSnapshot(ctx, tx, id, " FOR UPDATE")
		if err != nil {
			return err
		}
		if err := saveCharacterTx(ctx, tx, accountID, caller); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT slot FROM character WHERE account_id=$1 FOR UPDATE`, accountID)
		if err != nil {
			return fmt.Errorf("store: capsule: list slots: %w", err)
		}
		var used [maxAccountSlots]bool
		for rows.Next() {
			var sl int
			if err := rows.Scan(&sl); err != nil {
				rows.Close()
				return fmt.Errorf("store: capsule: scan slot: %w", err)
			}
			if sl >= 0 && sl < maxAccountSlots {
				used[sl] = true
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: capsule: list slots: %w", err)
		}
		for i, u := range used {
			if !u {
				slot = i
				break
			}
		}
		if slot < 0 {
			return ErrCapsuleNoSlot
		}
		var taken bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM character WHERE name=$1)`, name).Scan(&taken); err != nil {
			return fmt.Errorf("store: capsule: name check: %w", err)
		}
		if taken {
			return ErrCapsuleName
		}
		restoreCapsuleCharacter(&snap, slot, name)
		if _, err := insertCharacter(ctx, tx, accountID, snap); err != nil {
			return err
		}
		// insertCharacter writes the creation columns; the save writes the rest
		// (base score, quest flags, celestial sheets) and the kept items.
		if err := saveCharacterTx(ctx, tx, accountID, snap); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM capsule WHERE id=$1`, id); err != nil {
			return fmt.Errorf("store: capsule: delete %d: %w", id, err)
		}
		return nil
	})
	if err != nil {
		return -1, err
	}
	return slot, nil
}

// restoreCapsuleCharacter applies the legacy OutCapsule resets
// (CFileDB.cpp:1900-1920) to a snapshot.
func restoreCapsuleCharacter(ch *domain.Character, slot int, name string) {
	ch.Slot, ch.Name = slot, name
	ch.Coin, ch.GuildID, ch.GuildLevel = 0, 0, 0
	ch.Affects = nil
	ch.ShortSkill = domain.EmptyShortSkill()
	keepEquip := ch.Equip[:0]
	for _, it := range ch.Equip {
		if it.Slot == 0 || it.Slot >= capsuleLastEquip {
			keepEquip = append(keepEquip, it)
		}
	}
	ch.Equip = keepEquip
	keepCarry := ch.Carry[:0]
	for _, it := range ch.Carry {
		if it.Slot >= capsuleKeepCarry {
			keepCarry = append(keepCarry, it)
		}
	}
	ch.Carry = keepCarry
}
