package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestUseElixirCoragem checks _MSG_UseItem.cpp:3733-3766 through the real route.
func TestUseElixirCoragem(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(itemElixirCoragem))
	c := enterWorld(t, addr)
	defer c.Close()

	tests := []struct {
		name      string
		item      int16
		running   bool // an affect 30 is already active
		wantTime  uint32
		wantCarry int16
	}{
		{name: "one hour elixir", item: itemElixirCoragem, wantTime: affect1H},
		{name: "thirty day elixir is capped", item: itemElixirCoragem30, wantTime: affectTimeCap},
		{name: "refused while affect 30 runs", item: itemElixirCoragem, running: true, wantTime: 99, wantCarry: itemElixirCoragem},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				d.itemVolatiles = map[int]int{itemElixirCoragem: volElixirCoragem, itemElixirCoragem30: volElixirCoragem}
				s, e := w.SessionByName("Hero")
				e.Affect = [len(e.Affect)]world.Affect{}
				if tt.running {
					e.Affect[0] = world.Affect{Type: world.AffectForceMobDamage, Level: 2000, Time: 99}
				}
				e.Carry = [world.MaxCarry]world.Item{}
				e.Carry[0] = world.Item{Index: tt.item}

				body := protocol.MsgUseItemBody{SourType: world.ItemPlaceCarry, SourPos: 0}
				d.useItem(w, s, protocol.Header{}, body.Encode())

				slot := e.EmptyAffect(world.AffectForceMobDamage)
				if slot < 0 || e.Affect[slot].Type != world.AffectForceMobDamage || e.Affect[slot].Time != tt.wantTime {
					t.Fatalf("affect 30 = %+v, want Time %d", e.Affect, tt.wantTime)
				}
				if !tt.running && (e.Affect[slot].Value != 1 || e.Affect[slot].Level != elixirMobDamage) {
					t.Errorf("affect value/level = %d/%d, want 1/2000", e.Affect[slot].Value, e.Affect[slot].Level)
				}
				if e.Carry[0].Index != tt.wantCarry {
					t.Errorf("Carry[0] = %d, want %d", e.Carry[0].Index, tt.wantCarry)
				}
			})
		})
	}
}
