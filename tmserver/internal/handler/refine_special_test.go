package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

const (
	testSealed    = 1234 // Armadura Melpomene Selado
	testCelestial = 1005 // EF_MOBTYPE 3
	testEarring   = 600  // nPos 256
)

func specialFixture(t *testing.T) *refineFixture {
	f := newRefineFixture(t, alwaysRate(0), map[int][]content.BaseEffect{
		testCelestial: {{Eff: efMobType, Val: 3}},
	})
	f.d.itemPos = map[int]int{testEarring: earringPos}
	return f
}

func refined(index int16, level int) world.Item {
	it := world.Item{Index: index}
	refine.Bootstrap(&it)
	refine.Set(&it, level, 0)
	return it
}

// attempts refines a fresh copy of start many times and reports every resulting item.
func attempts(f *refineFixture, place, slot int, start world.Item, dust int16) (results []world.Item) {
	for range 300 {
		dst := &f.e.Carry[slot]
		if place == world.ItemPlaceEquip {
			dst = &f.e.Equip[slot]
		}
		*dst = start
		f.refineAt(dust, place, slot)
		results = append(results, *dst)
	}
	return results
}

// Sealed gear refines in the inventory on the celestial table and is destroyed on
// failure (_MSG_UseItem.cpp:224-375).
func TestRefineSealedInInventory(t *testing.T) {
	f := specialFixture(t)
	f.e.Carry[1] = refined(testSealed, 3)
	f.refineAt(itemPoeiraLac, world.ItemPlaceCarry, 1)
	if got := refine.Level(f.e.Carry[1]); got != 4 {
		t.Fatalf("level = %d, want 4 (100%% below +8)", got)
	}
	var up, destroyed int
	for _, it := range attempts(f, world.ItemPlaceCarry, 1, refined(testSealed, 8), itemPoeiraLac) {
		switch {
		case it.Empty():
			destroyed++
		case refine.Level(it) == 9:
			up++
		default:
			t.Fatalf("unexpected result %+v", it)
		}
	}
	if up == 0 || destroyed == 0 {
		t.Errorf("up = %d, destroyed = %d, want both", up, destroyed)
	}
	f.e.Carry[1] = refined(testSealed, 9)
	f.refineAt(itemPoeiraLac, world.ItemPlaceCarry, 1)
	if refine.Level(f.e.Carry[1]) != 9 || f.e.Carry[0].Empty() {
		t.Error("a +9 sealed item must be refused without spending the dust")
	}
}

// Celestial gear reaches +15 only when equipped; a failure drops it to +0
// (_MSG_UseItem.cpp:386-512).
func TestRefineCelestial(t *testing.T) {
	f := specialFixture(t)
	var up, reset int
	for _, it := range attempts(f, world.ItemPlaceEquip, 6, refined(testCelestial, 14), itemPoeiraLac) {
		switch {
		case it.Index == testCelestial && refine.Level(it) == 15:
			up++
		case it.Index == testCelestial && refine.Level(it) == 0:
			reset++
		default:
			t.Fatalf("unexpected result %+v", it)
		}
	}
	if up == 0 || reset == 0 {
		t.Errorf("up = %d, reset = %d, want both", up, reset)
	}
	f.e.Carry[1] = refined(testCelestial, 2)
	f.refineAt(itemPoeiraLac, world.ItemPlaceCarry, 1)
	if refine.Level(f.e.Carry[1]) != 2 || f.e.Carry[0].Empty() {
		t.Error("celestial gear in the inventory must be refused")
	}
}

// Earrings in slot 8 go past +9 with Lac at 15% and are destroyed on failure
// (_MSG_UseItem.cpp:716-800).
func TestRefineEarringPastNine(t *testing.T) {
	f := specialFixture(t)
	var up, destroyed int
	for _, it := range attempts(f, world.ItemPlaceEquip, earringSlot, refined(testEarring, 9), itemPoeiraLac) {
		switch {
		case it.Empty():
			destroyed++
		case refine.Level(it) == 10:
			up++
		default:
			t.Fatalf("unexpected result %+v", it)
		}
	}
	if up == 0 || destroyed <= up {
		t.Errorf("up = %d, destroyed = %d, want both, mostly destroyed", up, destroyed)
	}
}

// refineAt drags a dust from carry slot 0 onto place/slot.
func (f *refineFixture) refineAt(dust int16, place, slot int) {
	f.e.Carry[0] = world.Item{Index: dust}
	body := protocol.MsgUseItemBody{
		SourType: world.ItemPlaceCarry, SourPos: 0,
		DestType: int32(place), DestPos: int32(slot),
	}
	f.d.refineItem(f.w, f.s, f.e, body, 0, f.d.itemVolatiles[int(dust)])
}
