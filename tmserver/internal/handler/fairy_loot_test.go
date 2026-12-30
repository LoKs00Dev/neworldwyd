package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// The blue fairies and the Fada Dourada sell common gear and stacks the legacy fairy list
// (CMob.cpp:1281-1296); everything else reaches the bag as before.
func TestFairyLoot(t *testing.T) {
	const sword, ancient, ring, stoneOfLight = 1000, 1001, 1002, 3140
	f := newRefineFixture(t, alwaysRate(0), nil)
	f.d.itemPos = map[int]int{sword: 64, ancient: 64, ring: 256}
	f.d.itemPrices = map[int]int32{sword: 8000, ancient: 8000, ring: 8000, stoneOfLight: 700}
	f.d.itemGrades = map[int]int{ancient: 5}
	reset := func(fairy int16) {
		f.e.Carry = [world.MaxCarry]world.Item{}
		f.e.Coin = 0
		f.e.Equip[fairyEquipSlot] = world.Item{Index: fairy}
	}
	loot := func(it world.Item) bool { return f.d.fairyLoot(f.w, f.s, f.e, &it) }

	reset(3901)
	if !loot(world.Item{Index: sword}) || f.e.Coin != 8000/4 {
		t.Errorf("common sword: coin = %d, want sold for %d", f.e.Coin, 8000/4)
	}
	refined := world.Item{Index: sword, Effects: [3]world.Effect{{Effect: efSanc, Value: 2}}}
	for name, it := range map[string]world.Item{
		"refined": refined, "ancient": {Index: ancient}, "ring": {Index: ring}, "pedra da luz": {Index: stoneOfLight},
	} {
		if loot(it) || f.e.Coin != 8000/4 {
			t.Errorf("%s: taken by the fairy, coin %d", name, f.e.Coin)
		}
	}

	for _, index := range []int16{412, 4019, 4028, 4121} {
		reset(3901)
		f.e.Carry[3] = world.Item{Index: index}
		if !loot(world.Item{Index: index}) || itemAmount(f.e.Carry[3]) != 2 {
			t.Errorf("item %d not stacked: %+v", index, f.e.Carry[3])
		}
	}
	reset(3901)
	if loot(world.Item{Index: 412}) {
		t.Error("first unit must go to an empty slot by the normal path")
	}

	for _, blue := range []int16{3904, 3907} {
		reset(blue)
		if !loot(world.Item{Index: sword}) {
			t.Errorf("blue fairy %d did not sell", blue)
		}
	}

	reset(3913)
	if loot(world.Item{Index: sword}) {
		t.Error("the green 30-day fairy no longer sells")
	}

	reset(3914)
	f.e.Carry[0] = world.Item{Index: 412}
	if loot(world.Item{Index: sword}) || loot(world.Item{Index: 412}) || f.e.Coin != 0 {
		t.Error("only the blue and golden fairies sell and stack")
	}

	reset(itemFadaDourada)
	f.e.Carry[0] = world.Item{Index: 412}
	if !loot(world.Item{Index: sword}) || !loot(world.Item{Index: 412}) || f.e.Coin != 8000/4 {
		t.Errorf("golden fairy: coin %d, stack %+v", f.e.Coin, f.e.Carry[0])
	}

	reset(3901)
	f.e.Coin = coinCap
	if loot(world.Item{Index: sword}) || f.e.Coin != coinCap {
		t.Error("at the gold cap the item is kept, not lost")
	}
}

// ItemList.csv tags the 30-day fairy EF_MOBTYPE 2 (mortal only); every tier wears it.
func TestFairy30DaysAnyTier(t *testing.T) {
	f := newRefineFixture(t, alwaysRate(0), nil)
	f.d.itemPos = map[int]int{fairy30Days: 8192}
	f.d.itemEffects = map[int][]content.BaseEffect{
		fairy30Days: {{Eff: efClass, Val: 255}, {Eff: efMobType, Val: classMasterMortal}},
	}
	for _, tier := range []uint8{classMasterMortal, classMasterArch, classMasterCelestial} {
		f.e.ClassMaster = tier
		if !f.d.canWear(f.e, world.Item{Index: fairy30Days}, fairyEquipSlot) {
			t.Errorf("tier %d cannot wear the 30-day fairy", tier)
		}
	}
}
