//go:build integration

package store

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/internal/domain"
)

func TestPedraDaTrocaSwapsNames(t *testing.T) {
	s, ctx := freshStore(t)
	novo := domain.Character{Slot: 0, Name: "NickNovo", Equip: []domain.Item{{Slot: 13, Index: pedraTrocaMaior}}}
	velho := domain.Character{Slot: 1, Name: "NickVelho", Level: 300,
		Equip: []domain.Item{{Slot: 6, Index: 1100}, {Slot: 13, Index: pedraTrocaMenor}}}
	acc, err := s.SaveAccount(ctx, domain.Account{Name: "troca", PassHash: "h", Characters: []domain.Character{novo, velho}})
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range []domain.Character{novo, velho} {
		if err := s.SaveCharacter(ctx, acc, ch); err != nil {
			t.Fatal(err)
		}
	}
	chars, err := s.ListCharacters(ctx, acc)
	if err != nil || len(chars) != 2 {
		t.Fatalf("ListCharacters = %+v, %v", chars, err)
	}
	if chars[0].Name != "NickVelho" || chars[1].Name != "NickNovo" {
		t.Fatalf("names = %q/%q, want swapped", chars[0].Name, chars[1].Name)
	}
	for _, ch := range chars {
		for _, it := range ch.Equip {
			if it.Slot == pedraTrocaEquipSlot {
				t.Fatalf("slot %d still holds stone %d", ch.Slot, it.Index)
			}
		}
	}
	if len(chars[1].Equip) != 1 || chars[1].Equip[0].Index != 1100 {
		t.Fatalf("level-300 equip = %+v, want only the weapon left", chars[1].Equip)
	}
	// Consumed: a second read must not swap back.
	if again, err := s.ListCharacters(ctx, acc); err != nil || again[1].Name != "NickNovo" {
		t.Fatalf("second list = %+v, %v; want no second swap", again, err)
	}
}

func TestPedraDaTrocaNeedsBothStones(t *testing.T) {
	s, ctx := freshStore(t)
	a := domain.Character{Slot: 0, Name: "Um", Equip: []domain.Item{{Slot: 13, Index: pedraTrocaMaior}}}
	b := domain.Character{Slot: 1, Name: "Dois", Equip: []domain.Item{{Slot: 13, Index: pedraTrocaMaior}}}
	acc, err := s.SaveAccount(ctx, domain.Account{Name: "troca2", PassHash: "h", Characters: []domain.Character{a, b}})
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range []domain.Character{a, b} {
		if err := s.SaveCharacter(ctx, acc, ch); err != nil {
			t.Fatal(err)
		}
	}
	chars, err := s.ListCharacters(ctx, acc)
	if err != nil || chars[0].Name != "Um" || len(chars[0].Equip) != 1 {
		t.Fatalf("two Maiores swapped or consumed: %+v, %v", chars, err)
	}
}

// The live case: NyLoOks Mortal + its Arch twin NyLoOks, and a new Mortal LoKS.
// Maior on LoKS, Menor on the Arch: the Arch becomes LoKS and LoKS becomes
// NyLoOks, a same-account duplicate of the Mortal twin (allowed, 0035).
func TestPedraDaTrocaArchTwinClash(t *testing.T) {
	s, ctx := freshStore(t)
	mortal := domain.Character{Slot: 0, Name: "NyLoOks", ClassMaster: 2}
	novo := domain.Character{Slot: 1, Name: "LoKS", ClassMaster: 2, Equip: []domain.Item{{Slot: 13, Index: pedraTrocaMaior}}}
	arch := domain.Character{Slot: 2, Name: "NyLoOks", ClassMaster: 1, Equip: []domain.Item{{Slot: 13, Index: pedraTrocaMenor}}}
	acc, err := s.SaveAccount(ctx, domain.Account{Name: "twin", PassHash: "h", Characters: []domain.Character{mortal, novo, arch}})
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range []domain.Character{mortal, novo, arch} {
		if err := s.SaveCharacter(ctx, acc, ch); err != nil {
			t.Fatal(err)
		}
	}
	chars, err := s.ListCharacters(ctx, acc)
	if err != nil {
		t.Fatalf("ListCharacters must not fail: %v", err)
	}
	if chars[0].Name != "NyLoOks" || chars[1].Name != "NyLoOks" || chars[2].Name != "LoKS" {
		t.Fatalf("names = %q/%q/%q, want NyLoOks/NyLoOks/LoKS", chars[0].Name, chars[1].Name, chars[2].Name)
	}
	if len(chars[1].Equip) != 0 || len(chars[2].Equip) != 0 {
		t.Fatalf("stones not consumed: %+v / %+v", chars[1].Equip, chars[2].Equip)
	}
}

// Migration 0035: a duplicate (name, tier) is still refused across accounts.
func TestNameStillUniqueAcrossAccounts(t *testing.T) {
	s, ctx := freshStore(t)
	if _, err := s.SaveAccount(ctx, domain.Account{Name: "a1", PassHash: "h", Characters: []domain.Character{{Slot: 0, Name: "Igual", ClassMaster: 2}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAccount(ctx, domain.Account{Name: "a2", PassHash: "h", Characters: []domain.Character{{Slot: 0, Name: "Igual", ClassMaster: 2}}}); err == nil {
		t.Fatal("second account took the same name in the same tier")
	}
}
