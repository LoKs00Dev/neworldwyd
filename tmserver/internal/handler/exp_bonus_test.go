package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/level"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestFairyExpBonus(t *testing.T) {
	d := New(Config{})
	e := &world.Entity{}
	e.Equip[fairyEquipSlot] = world.Item{Index: 3900}
	if got := d.equipExpBonus(e); got != 16 {
		t.Errorf("fada verde 3d = %d, want 16", got)
	}
	e.Equip[fairyEquipSlot] = world.Item{Index: 3902}
	if got := d.equipExpBonus(e); got != 32 {
		t.Errorf("fada vermelha = %d, want 32", got)
	}
}

func TestEquipGrade7ExpBonus(t *testing.T) {
	d := New(Config{ItemGrades: map[int]int{900: 7}})
	e := &world.Entity{}
	e.Equip[0] = world.Item{Index: 900}
	if got := d.equipExpBonus(e); got != 2 {
		t.Errorf("grade 7 = %d, want 2", got)
	}
}

func TestEquipGemSapphireExpBonus(t *testing.T) {
	d := New(Config{})
	e := &world.Entity{}
	e.Equip[1] = world.Item{Index: 100, Effects: [3]world.Effect{{Effect: efSanc, Value: 232}}}
	if got := itemGem(e.Equip[1]); got != 2 {
		t.Fatalf("itemGem(232) = %d, want 2", got)
	}
	if got := d.equipExpBonus(e); got != 2 {
		t.Errorf("safira gem = %d, want 2", got)
	}
}

func TestExpBonusCombined(t *testing.T) {
	d := New(Config{ItemGrades: map[int]int{900: 7}})
	e := &world.Entity{}
	e.Affect[0] = world.Affect{Type: world.AffectExpChest}
	e.Equip[fairyEquipSlot] = world.Item{Index: 3900}
	e.Equip[0] = world.Item{Index: 900}
	applyAffectScore(e)
	e.EquipExpBonus = d.equipExpBonus(e)
	if got := d.expBonus(e); got != 118 {
		t.Errorf("total exp bonus = %d, want 118 (100+16+2)", got)
	}
}

func TestFairyDropBonus(t *testing.T) {
	d := New(Config{ItemGrades: map[int]int{900: 5}})
	for _, tc := range []struct {
		fairy int16
		want  int32
	}{{3900, 0}, {3901, 32}, {3902, 16}, {3905, 16}, {3908, 16}, {3904, 32}, {3907, 32}} {
		e := &world.Entity{}
		e.Equip[fairyEquipSlot] = world.Item{Index: tc.fairy}
		if got := d.equipDropBonus(e); got != tc.want {
			t.Errorf("fada %d drop = %d, want %d", tc.fairy, got, tc.want)
		}
	}
	for _, blue := range []int16{3904, 3907} {
		if got := fairyExpBonus(blue); got != 0 {
			t.Errorf("fada %d exp = %d, want 0", blue, got)
		}
	}
	e := &world.Entity{}
	e.Equip[fairyEquipSlot] = world.Item{Index: 3901}
	e.Equip[0] = world.Item{Index: 900}
	if got := d.equipDropBonus(e); got != 40 {
		t.Errorf("fada azul + grade 5 = %d, want 40", got)
	}
}

func TestExpQuarter(t *testing.T) {
	cur, next := level.NextLevelExpTier(9, 0), level.NextLevelExpTier(10, 0)
	q := (next - cur) / 4
	for _, tc := range []struct {
		exp  int64
		want int8
	}{{cur, 0}, {cur + q - 1, 0}, {cur + q, 1}, {cur + 2*q, 2}, {cur + 3*q + 5, 3}} {
		if got := expQuarter(tc.exp, 10, 0); got != tc.want {
			t.Errorf("expQuarter(%d) = %d, want %d", tc.exp, got, tc.want)
		}
	}
}
