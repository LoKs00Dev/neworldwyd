//go:build integration

package store

import (
	"errors"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/internal/domain"
)

func TestRedeemDonateItemConsumesAndCredits(t *testing.T) {
	s, ctx := freshStore(t)
	accountID, err := s.SaveAccount(ctx, domain.Account{Name: "cosmo", PassHash: "hash", Characters: []domain.Character{
		{Slot: 0, Name: "Hero", Carry: []domain.Item{{Slot: 1, Index: 3394}, {Slot: 2, Index: 1100}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	bal, err := s.RedeemDonateItem(ctx, accountID, domain.Character{Slot: 0, Carry: []domain.Item{{Slot: 2, Index: 1100}}}, 1000)
	if err != nil || bal != 1000 {
		t.Fatalf("redeem = %d, %v; want 1000", bal, err)
	}
	ch, err := s.LoadCharacter(ctx, accountID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(ch.Carry) != 1 || ch.Carry[0].Index != 1100 {
		t.Fatalf("carry after redeem = %+v, want only the untouched 1100", ch.Carry)
	}

	// A missing slot rolls back: no credit, no item change.
	if _, err := s.RedeemDonateItem(ctx, accountID, domain.Character{Slot: 3}, 500); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing slot err = %v, want ErrNotFound", err)
	}
	if got, err := s.DonateBalance(ctx, accountID); err != nil || got != 1000 {
		t.Fatalf("balance after rollback = %d, %v; want 1000", got, err)
	}
	if _, err := s.RedeemDonateItem(ctx, accountID, domain.Character{Slot: 0}, 0); !errors.Is(err, ErrInvalidDonateAmount) {
		t.Fatalf("zero amount err = %v", err)
	}

	// A negative amount spends the wallet (NPC donate shop), never below zero.
	bought := domain.Character{Slot: 0, Carry: []domain.Item{{Slot: 2, Index: 1100}, {Slot: 3, Index: 3393}}}
	if _, err := s.RedeemDonateItem(ctx, accountID, bought, -1001); !errors.Is(err, ErrInsufficientDonate) {
		t.Fatalf("overspend err = %v, want ErrInsufficientDonate", err)
	}
	if ch, err := s.LoadCharacter(ctx, accountID, 0); err != nil || len(ch.Carry) != 1 {
		t.Fatalf("carry after overspend = %+v, %v; want unchanged", ch.Carry, err)
	}
	if bal, err := s.RedeemDonateItem(ctx, accountID, bought, -1000); err != nil || bal != 0 {
		t.Fatalf("spend = %d, %v; want 0", bal, err)
	}
	if ch, err := s.LoadCharacter(ctx, accountID, 0); err != nil || len(ch.Carry) != 2 {
		t.Fatalf("carry after spend = %+v, %v; want the bought item", ch.Carry, err)
	}
}
