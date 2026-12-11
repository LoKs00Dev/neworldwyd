package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Login rewrites EF_DAMAGEADD/EF_DAMAGE2 to EF_DAMAGE on weapons only
// (ProcessDBMessage.cpp:438, :696).
func TestNormalizeWeaponDamage(t *testing.T) {
	d := New(Config{ItemPos: map[int]int{1: nPosWeapon1, 2: nPosWeapon2, 3: 32}})
	item := func(idx int16) world.Item {
		it := world.Item{Index: idx}
		it.Effects[0].Effect, it.Effects[0].Value = efDamageAdd, 9
		it.Effects[1].Effect = efDamage2
		it.Effects[2].Effect = efMagic
		return it
	}
	items := []world.Item{item(1), item(2), item(3), {}}
	d.normalizeWeaponDamage(items)
	for i, want := range [][3]uint8{
		{efDamage, efDamage, efMagic},
		{efDamage, efDamage, efMagic},
		{efDamageAdd, efDamage2, efMagic},
		{},
	} {
		got := [3]uint8{items[i].Effects[0].Effect, items[i].Effects[1].Effect, items[i].Effects[2].Effect}
		if got != want {
			t.Errorf("item %d effects = %v, want %v", i, got, want)
		}
	}
	if items[0].Effects[0].Value != 9 {
		t.Errorf("value = %d, want 9 (only the effect id changes)", items[0].Effects[0].Value)
	}
}
