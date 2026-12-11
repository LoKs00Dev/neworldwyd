package handler

import (
	"encoding/binary"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestCanWear covers BASE_CanEquip beyond the slot mask and stat requirements
// (Basedef.cpp:4968-5022): hands, class, EF_MOBTYPE tier and the helmet rule.
func TestCanWear(t *testing.T) {
	class := func(mask int16) content.BaseEffect { return content.BaseEffect{Eff: efClass, Val: mask} }
	tier := func(v int16) content.BaseEffect { return content.BaseEffect{Eff: efMobType, Val: v} }
	const all = 255
	d := New(Config{
		Log:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		ItemPos:    map[int]int{1: 64, 2: 192, 3: 128, 4: 64, 5: 4, 6: 4, 7: 4, 8: 4, 9: 2, 747: 2},
		ItemUnique: map[int]int{4: 46},
		ItemEffects: map[int][]content.BaseEffect{
			1: {class(all)}, 2: {class(all)}, 3: {class(all)}, 4: {class(all)},
			5: {class(1 << 1)}, 6: {class(all), tier(classMasterArch)},
			7: {class(all), tier(classMasterMortal)}, 8: {class(all), tier(classMasterCelestial)},
			9: {class(all)}, 747: {class(all)},
		},
	})
	cases := []struct {
		name   string
		tier   uint8
		class  uint8
		idx    int16
		dst    int
		other  int16 // item in the other hand
		expect bool
	}{
		{"two-handed alone", classMasterMortal, 0, 1, 6, 0, true},
		{"two-handed beside shield", classMasterMortal, 0, 1, 6, 3, false},
		{"shield beside two-handed", classMasterMortal, 0, 3, 7, 1, false},
		{"unique 46 two-hander keeps shield", classMasterMortal, 0, 4, 6, 3, true},
		{"shield beside unique 46", classMasterMortal, 0, 3, 7, 4, true},
		{"unique 46 beside weapon", classMasterMortal, 0, 4, 6, 2, false},
		{"own class", classMasterMortal, 1, 5, 2, 0, true},
		{"other class", classMasterMortal, 0, 5, 2, 0, false},
		{"arch item on mortal", classMasterMortal, 0, 6, 2, 0, false},
		{"arch item on arch", classMasterArch, 0, 6, 2, 0, true},
		{"mortal item on arch", classMasterArch, 0, 7, 2, 0, false},
		{"celestial item on arch", classMasterArch, 0, 8, 2, 0, false},
		{"celestial item on celestial", classMasterCelestial, 0, 8, 2, 0, true},
		{"helmet on mortal", classMasterMortal, 0, 9, 1, 0, true},
		{"helmet on arch", classMasterArch, 0, 9, 1, 0, false},
		{"crown on arch", classMasterArch, 0, 747, 1, 0, true},
	}
	for _, c := range cases {
		e := &world.Entity{ClassMaster: c.tier, Class: c.class}
		if c.other != 0 {
			e.Equip[13-c.dst] = world.Item{Index: c.other}
		}
		if got := d.canWear(e, world.Item{Index: c.idx}, c.dst); got != c.expect {
			t.Errorf("%s: canWear = %v, want %v", c.name, got, c.expect)
		}
	}
}

// A second weapon in the left hand needs 30% more than listed (Basedef.cpp:5030-5048).
func TestOffhandRequirement(t *testing.T) {
	d := New(Config{
		Log:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		ItemReqs:    map[int]content.ItemReq{2: {Str: 100}},
		ItemEffects: map[int][]content.BaseEffect{2: {{Eff: efWType, Val: 2}}},
	})
	e := &world.Entity{ClassMaster: classMasterMortal, Str: 129}
	sword := world.Item{Index: 2}
	if !d.meetsEquipReq(e, sword, 6) {
		t.Error("right hand rejected with 129 of 100 Str")
	}
	if d.meetsEquipReq(e, sword, 7) {
		t.Error("left hand accepted with 129 of 130 Str")
	}
	e.Str = 130
	if !d.meetsEquipReq(e, sword, 7) {
		t.Error("left hand rejected with 130 Str")
	}
}

// The real starter gear of every class must still be wearable by its class.
func TestStarterGearIsWearable(t *testing.T) {
	baseMobs, err := content.LoadBaseMobs(filepath.Join("..", "..", "..", "Release"))
	if err != nil {
		t.Fatalf("load BaseMobs: %v", err)
	}
	cfg := equipmentResourcesConfig(t)
	cfg.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	d := New(cfg)
	for class := range 4 {
		e := &world.Entity{ClassMaster: classMasterMortal, Class: uint8(class)}
		for slot := 1; slot < world.MaxEquip; slot++ {
			off := 140 + slot*8 // STRUCT_MOB.Equip @140, 8 bytes per STRUCT_ITEM
			it := world.Item{Index: int16(binary.LittleEndian.Uint16(baseMobs[class][off:]))}
			if !it.Empty() && !d.canWear(e, it, slot) {
				t.Errorf("class %d: starter item %d rejected in slot %d", class, it.Index, slot)
			}
		}
	}
}
