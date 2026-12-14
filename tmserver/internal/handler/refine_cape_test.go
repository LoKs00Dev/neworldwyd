package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestRefineCapeDustClosedToCelestials: the cape of a celestial/sub-celestial
// refines only through the Odin recipe 11; Ori/Lac are refused and kept. A mortal
// still refines its cape with dust.
func TestRefineCapeDustClosedToCelestials(t *testing.T) {
	for _, tc := range []struct {
		name   string
		master uint8
		want   int
	}{
		{"celestial", classMasterCelestial, 0},
		{"subcelestial", classMasterSCelestial, 0},
		{"mortal", classMasterMortal, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newRefineFixture(t, alwaysRate(100), nil)
			f.e.ClassMaster = tc.master
			f.e.Equip[capeEquipSlot] = world.Item{Index: itemArmor}
			f.e.Carry[0] = world.Item{Index: itemPoeiraLac}
			body := protocol.MsgUseItemBody{
				SourType: world.ItemPlaceCarry, SourPos: 0,
				DestType: world.ItemPlaceEquip, DestPos: capeEquipSlot,
			}
			f.d.refineItem(f.w, f.s, f.e, body, 0, volDustLac)
			if got := refine.Level(f.e.Equip[capeEquipSlot]); got != tc.want {
				t.Errorf("cape level = %d, want %d", got, tc.want)
			}
			if tc.want == 0 && f.e.Carry[0].Empty() {
				t.Error("dust consumed on a refused refine")
			}
		})
	}
}
