package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestGoldDragon ports GOLD_DRAGON (_MSG_Quest.cpp:1471-1625): the Treasure Map
// combine runs first, then the seven-crystal enchant of a +0 weapon.
func TestGoldDragon(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	var npc int
	runInLoop(t, w, func() {
		npc = w.SpawnMob(npcTemplate(t, "Dragao_Dourado"), 6, 6)
		if npc < world.MaxUser || !isGoldDragonNPC(w.Entity(npc)) {
			t.Fatal("Dragao_Dourado spawn/route failed")
		}
		// The test dispatcher has no item catalog: give the weapon a weapon
		// nPos and ReqLvl so SetItemBonus rolls (nPos 0 would skip the roll).
		d.itemPos = map[int]int{900: 64}
		d.itemReqs = map[int]content.ItemReq{900: {Lvl: 40}}
	})
	const (
		crystalBase = 20 // carry slot of Cristal I; II..VII follow
		weapon      = 900
		spare       = 30 // an unrelated item that must survive
		spareItem   = 412
	)
	crystals := func(e *world.Entity) {
		for k := range crystalCount {
			e.Carry[crystalBase+k] = world.Item{Index: int16(crystalFirst + k)}
		}
	}
	mapBlock := func(e *world.Entity, at int) {
		for k, off := range treasureMapOffsets {
			e.Carry[at+off] = world.Item{Index: int16(treasureMapFirst + k)}
		}
	}
	count := func(e *world.Entity, lo, hi int16) int {
		n := 0
		for _, it := range e.Carry {
			if it.Index >= lo && it.Index <= hi {
				n++
			}
		}
		return n
	}
	tests := []struct {
		name         string
		setup        func(e *world.Entity)
		wantCrystals int // crystals left in the carry
		wantMaps     int // pieces 788..793 left
		wantChests   int // Baú do Tesouro VII made
		wantEnchant  bool
	}{
		{
			name:        "enchants a plain weapon",
			setup:       func(e *world.Entity) { crystals(e); e.Equip[6] = world.Item{Index: weapon} },
			wantEnchant: true,
		},
		{
			name: "missing one crystal",
			setup: func(e *world.Entity) {
				crystals(e)
				e.Carry[crystalBase+6] = world.Item{}
				e.Equip[6] = world.Item{Index: weapon}
			},
			wantCrystals: 6,
		},
		{
			name:         "no weapon equipped",
			setup:        crystals,
			wantCrystals: 7,
		},
		{
			name: "refined weapon refused",
			setup: func(e *world.Entity) {
				crystals(e)
				e.Equip[6] = world.Item{Index: weapon, Effects: [3]world.Effect{{Effect: efSanc, Value: 9}}}
			},
			wantCrystals: 7,
		},
		{
			name:  "complete map in the 2x3 block is consumed",
			setup: func(e *world.Entity) { mapBlock(e, 1) },
		},
		{
			name: "loose pieces become chests",
			setup: func(e *world.Entity) {
				e.Carry[0] = world.Item{Index: treasureMapFirst}
				e.Carry[5] = world.Item{Index: treasureMapLast}
			},
			wantChests: 2,
		},
		{
			name: "map goes before crystals",
			setup: func(e *world.Entity) {
				mapBlock(e, 0)
				crystals(e)
				e.Equip[6] = world.Item{Index: weapon}
			},
			wantCrystals: 7,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				s, e := w.SessionByName("Hero")
				e.Carry = [world.MaxCarry]world.Item{}
				e.Carry[spare] = world.Item{Index: spareItem}
				e.Equip[6] = world.Item{}
				tt.setup(e)
				before := e.Equip[6]

				d.quest(w, s, protocol.Header{}, protocol.EncodeStandardParm2(int32(npc), 0))

				if got := count(e, crystalFirst, crystalFirst+crystalCount-1); got != tt.wantCrystals {
					t.Errorf("crystals left = %d, want %d", got, tt.wantCrystals)
				}
				if got := count(e, treasureMapFirst, treasureMapLast); got != tt.wantMaps {
					t.Errorf("map pieces left = %d, want %d", got, tt.wantMaps)
				}
				if got := count(e, treasureChestVII, treasureChestVII); got != tt.wantChests {
					t.Errorf("chests = %d, want %d", got, tt.wantChests)
				}
				if e.Carry[spare].Index != spareItem {
					t.Errorf("unrelated carry item touched: %+v", e.Carry[spare])
				}
				if e.Equip[6].Index != before.Index {
					t.Fatalf("weapon index changed: %d -> %d", before.Index, e.Equip[6].Index)
				}
				if !tt.wantEnchant && e.Equip[6] != before {
					t.Errorf("weapon changed without enchant: %+v -> %+v", before, e.Equip[6])
				}
				if tt.wantEnchant && itemSanc(e.Equip[6]) != 0 {
					t.Errorf("enchanted weapon got refined: %+v", e.Equip[6])
				}
				if tt.wantEnchant && e.Equip[6].Effects == ([3]world.Effect{}) {
					t.Errorf("enchant rolled no effect: %+v", e.Equip[6])
				}
			})
		})
	}
}
