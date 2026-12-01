package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/rng"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// omagoSeed finds a seed whose first Intn(101) passes (or fails) rate.
func omagoSeed(t *testing.T, rate int, pass bool) uint32 {
	t.Helper()
	for seed := uint32(1); seed < 10000; seed++ {
		if (rng.NewSeeded(seed).Intn(101) <= rate) == pass {
			return seed
		}
	}
	t.Fatal("no seed")
	return 0
}

// TestUseOmago checks _MSG_UseItem.cpp:1564-1685 through the real route.
func TestUseOmago(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(omagoBase))
	c := enterWorld(t, addr)
	defer c.Close()

	mount := func(index int16, level uint8) world.Item {
		m := world.Item{Index: index}
		setMountHP(&m, 100)
		m.Effects[1].Effect = level
		return m
	}
	tests := []struct {
		name      string
		item      int16
		mount     world.Item
		seedPass  *bool // adult roll outcome; nil = no roll
		wantIndex int16
		wantLevel uint8 // Effects[1].Effect afterwards
		wantUsed  bool
	}{
		{name: "baby levels up", item: 2392, mount: mount(2332, 5), wantIndex: 2332, wantLevel: 6, wantUsed: true},
		{name: "porco grows at 25", item: 2390, mount: mount(2330, 24), wantIndex: 2360, wantLevel: 0, wantUsed: true},
		{name: "wrong species", item: 2391, mount: mount(2330, 5), wantIndex: 2330, wantLevel: 5},
		{name: "adult at 120 refused", item: 2390, mount: mount(2360, 120), wantIndex: 2360, wantLevel: 120},
		{name: "adult success", item: 2390, mount: mount(2360, 105), seedPass: ptr(true), wantIndex: 2360, wantLevel: 106, wantUsed: true},
		{name: "adult fail keeps or loses a level", item: 2390, mount: mount(2360, 105), seedPass: ptr(false), wantIndex: 2360, wantLevel: 105, wantUsed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				d.itemVolatiles = map[int]int{}
				for i := range 30 {
					d.itemVolatiles[omagoBase+i] = volOmago
				}
				if tt.seedPass != nil {
					*w.Rand() = *rng.NewSeeded(omagoSeed(t, omagoGrowthRate[int(tt.mount.Effects[1].Effect)/10], *tt.seedPass))
				}
				s, e := w.SessionByName("Hero")
				e.Carry = [world.MaxCarry]world.Item{}
				e.Carry[0] = world.Item{Index: tt.item}
				e.Equip[mountEquipSlot] = tt.mount

				body := protocol.MsgUseItemBody{SourType: world.ItemPlaceCarry, SourPos: 0, DestType: world.ItemPlaceEquip, DestPos: mountEquipSlot}
				d.useItem(w, s, protocol.Header{}, body.Encode())

				m := e.Equip[mountEquipSlot]
				if m.Index != tt.wantIndex {
					t.Errorf("mount index = %d, want %d", m.Index, tt.wantIndex)
				}
				lvl := m.Effects[1].Effect
				if tt.seedPass != nil && !*tt.seedPass {
					if lvl != tt.wantLevel && lvl != tt.wantLevel-1 {
						t.Errorf("level = %d, want %d or %d", lvl, tt.wantLevel, tt.wantLevel-1)
					}
				} else if lvl != tt.wantLevel {
					t.Errorf("level = %d, want %d", lvl, tt.wantLevel)
				}
				if used := e.Carry[0].Index == 0; used != tt.wantUsed {
					t.Errorf("item consumed = %v, want %v", used, tt.wantUsed)
				}
			})
		})
	}
}

func ptr[T any](v T) *T { return &v }
