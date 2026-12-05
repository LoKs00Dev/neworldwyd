//go:build integration

package store

import (
	"errors"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/internal/domain"
)

func TestSaveCharacterAndCargoIsAtomic(t *testing.T) {
	s, ctx := freshStore(t)
	accID, err := s.SaveAccount(ctx, domain.Account{
		Name: "auto", PassHash: "$argon2id$hash", CargoCoin: 100,
		Characters: []domain.Character{{Slot: 0, Name: "auto"}},
	})
	if err != nil {
		t.Fatalf("SaveAccount: %v", err)
	}
	items := []domain.Item{{Slot: 3, Index: 3300}}
	if err := s.SaveCharacterAndCargo(ctx, accID, domain.Character{Slot: 0, Name: "auto", Coin: 7}, 900, items); err != nil {
		t.Fatalf("SaveCharacterAndCargo: %v", err)
	}
	coin, got, err := s.LoadCargo(ctx, accID)
	if err != nil || coin != 900 || len(got) != 1 || got[0].Index != 3300 {
		t.Fatalf("cargo = %d %+v err=%v", coin, got, err)
	}
	// A character that does not exist rolls the cargo write back too.
	err = s.SaveCharacterAndCargo(ctx, accID, domain.Character{Slot: 3, Name: "ghost"}, 1, nil)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing character: err = %v", err)
	}
	if coin, got, err = s.LoadCargo(ctx, accID); err != nil || coin != 900 || len(got) != 1 {
		t.Fatalf("cargo changed by a failed autosave: %d %+v err=%v", coin, got, err)
	}
}
