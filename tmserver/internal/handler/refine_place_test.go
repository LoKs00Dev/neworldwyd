package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// The legacy refines only equipped gear: in the inventory just the sealed items,
// never the face slot, and slots 12..14 only for a few ids and mount eggs
// (_MSG_UseItem.cpp:183-370).
func TestRefinePlacement(t *testing.T) {
	cases := []struct {
		name        string
		place, slot int
		index       int16
		want        bool
	}{
		{"equipped armor", world.ItemPlaceEquip, 2, itemArmor, true},
		{"mantle slot", world.ItemPlaceEquip, 15, itemArmor, true},
		{"armor in inventory", world.ItemPlaceCarry, 1, itemArmor, false},
		{"egg in inventory", world.ItemPlaceCarry, 1, 2304, false},
		{"face slot", world.ItemPlaceEquip, 0, itemArmor, false},
		{"slot 13 ordinary item", world.ItemPlaceEquip, 13, itemArmor, false},
		{"slot 13 Imp", world.ItemPlaceEquip, 13, 753, true},
		{"equipped egg", world.ItemPlaceEquip, mountEquipSlot, 2304, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newRefineFixture(t, alwaysRate(100), nil)
			dst := f.d.itemSlot(f.w, f.s, f.e, tc.place, tc.slot)
			*dst = world.Item{Index: tc.index}

			f.refineAt(itemPoeiraLac, tc.place, tc.slot)

			got := dst.Index != tc.index || refine.Level(*dst) == 1 // an egg hatches instead
			if got != tc.want {
				t.Errorf("refined = %v, want %v (item %+v)", got, tc.want, *dst)
			}
			if spent := f.e.Carry[0].Empty(); spent != tc.want {
				t.Errorf("dust spent = %v, want %v", spent, tc.want)
			}
		})
	}
}
