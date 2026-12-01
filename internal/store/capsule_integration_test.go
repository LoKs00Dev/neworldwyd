//go:build integration

package store

import (
	"errors"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/internal/domain"
)

func TestCapsuleRoundTrip(t *testing.T) {
	s, ctx := freshStore(t)
	sealed := domain.Character{
		Slot: 0, Name: "Selado", ClassMaster: 5, Level: 150, Coin: 100, GuildID: 3, GuildLevel: 9,
		Equip: []domain.Item{{Slot: 0, Index: 11}, {Slot: 1, Index: 1100}, {Slot: 15, Index: 3199}},
		Carry: []domain.Item{{Slot: 0, Index: 400}, {Slot: 60, Index: 3467}},
	}
	srcAcc, err := s.SaveAccount(ctx, domain.Account{Name: "seller", PassHash: "h", Characters: []domain.Character{sealed}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCharacter(ctx, srcAcc, sealed); err != nil {
		t.Fatal(err)
	}
	id, err := s.PutInCapsule(ctx, srcAcc, sealed)
	if err != nil || id <= 0 {
		t.Fatalf("PutInCapsule = %d, %v", id, err)
	}
	if _, err := s.LoadCharacter(ctx, srcAcc, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("sealed slot still loads: %v", err)
	}
	dels, err := s.PendingItemDeliveries(ctx, srcAcc)
	if err != nil || len(dels) != 1 {
		t.Fatalf("deliveries = %+v, %v; want the seal", dels, err)
	}
	if it := dels[0].Item; it.Index != 3443 || it.Eff1 != 59 || it.Eff2 != 59 || int32(it.EffV1)*256+int32(it.EffV2) != id {
		t.Fatalf("seal item = %+v, want 3443 carrying id %d", it, id)
	}
	if snap, err := s.CapsuleSnapshot(ctx, id); err != nil || snap.Level != 150 {
		t.Fatalf("snapshot = %+v, %v", snap, err)
	}

	holder := domain.Character{Slot: 0, Name: "Dono", Carry: []domain.Item{{Slot: 5, Index: 1100}}}
	dstAcc, err := s.SaveAccount(ctx, domain.Account{Name: "buyer", PassHash: "h", Characters: []domain.Character{holder}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.OutCapsule(ctx, dstAcc, domain.Character{Slot: 0}, id, "Dono"); !errors.Is(err, ErrCapsuleName) {
		t.Fatalf("taken name err = %v, want ErrCapsuleName", err)
	}
	// The failed attempt rolled back the caller save too.
	if ch, _ := s.LoadCharacter(ctx, dstAcc, 0); len(ch.Carry) != 1 {
		t.Fatalf("caller carry after failed out = %+v, want untouched", ch.Carry)
	}
	slot, err := s.OutCapsule(ctx, dstAcc, domain.Character{Slot: 0}, id, "Novo")
	if err != nil || slot != 1 {
		t.Fatalf("OutCapsule = %d, %v; want slot 1", slot, err)
	}
	got, err := s.LoadCharacter(ctx, dstAcc, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Novo" || got.Level != 150 || got.ClassMaster != 5 || got.Coin != 0 || got.GuildID != 0 {
		t.Fatalf("restored = %+v", got)
	}
	if len(got.Equip) != 2 || got.Equip[0].Slot != 0 || got.Equip[1].Slot != 15 {
		t.Fatalf("restored equip = %+v, want slots 0 and 15", got.Equip)
	}
	if len(got.Carry) != 1 || got.Carry[0].Slot != 60 {
		t.Fatalf("restored carry = %+v, want only slot 60", got.Carry)
	}
	if ch, _ := s.LoadCharacter(ctx, dstAcc, 0); len(ch.Carry) != 0 {
		t.Fatalf("caller carry = %+v, want the seal consumed", ch.Carry)
	}
	if _, err := s.OutCapsule(ctx, dstAcc, domain.Character{Slot: 0}, id, "Outro"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second out err = %v, want ErrNotFound", err)
	}
}

func TestOutCapsuleNoFreeSlot(t *testing.T) {
	s, ctx := freshStore(t)
	acc, err := s.SaveAccount(ctx, domain.Account{Name: "full", PassHash: "h", Characters: []domain.Character{
		{Slot: 0, Name: "A0", ClassMaster: 5}, {Slot: 1, Name: "A1"}, {Slot: 2, Name: "A2"}, {Slot: 3, Name: "A3"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.PutInCapsule(ctx, acc, domain.Character{Slot: 0, Name: "A0", ClassMaster: 5})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCharacter(ctx, acc, domain.Character{Slot: 0, Name: "B0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.OutCapsule(ctx, acc, domain.Character{Slot: 1}, id, "Novo"); !errors.Is(err, ErrCapsuleNoSlot) {
		t.Fatalf("err = %v, want ErrCapsuleNoSlot", err)
	}
}
