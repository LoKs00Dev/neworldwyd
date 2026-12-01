package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestRacaoKinds(t *testing.T) {
	tests := []struct {
		mount, racao int16
		match        bool
	}{
		{mount: 2330, racao: 2420, match: true},  // Porco
		{mount: 2331, racao: 3368, match: true},  // Javali, premium ration
		{mount: 2338, racao: 2426, match: true},  // 8 eats the Cavalo (6) ration
		{mount: 2359, racao: 2439, match: true},  // 29 → 19 (Pantera Negra)
		{mount: 2360, racao: 2420, match: true},  // adult Porco
		{mount: 2330, racao: 2421, match: false}, // Porco vs Javali
	}
	for _, tt := range tests {
		if got := racaoMountKind(tt.mount) == racaoKind(tt.racao); got != tt.match {
			t.Errorf("mount %d / ration %d match = %v, want %v", tt.mount, tt.racao, got, tt.match)
		}
	}
}

// TestUseRacao checks _MSG_UseItem.cpp:1477-1562 through the real route.
func TestUseRacao(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(2420))
	c := enterWorld(t, addr)
	defer c.Close()

	tests := []struct {
		name      string
		racao     int16
		mountHP   int16
		feed      uint8
		destPos   int32
		wantHP    int16
		wantFeed  uint8
		wantCarry int16 // ration left in Carry[0]
	}{
		{name: "feeds a living mount", racao: 2420, mountHP: 100, feed: 10, destPos: 14, wantHP: 5100, wantFeed: 12},
		{name: "hp and feed are capped", racao: 2420, mountHP: 29000, feed: 99, destPos: 14, wantHP: 30000, wantFeed: 100},
		{name: "wrong species", racao: 2421, mountHP: 100, feed: 10, destPos: 14, wantHP: 100, wantFeed: 10, wantCarry: 2421},
		{name: "dead mount", racao: 2420, mountHP: 0, feed: 10, destPos: 14, wantHP: 0, wantFeed: 10, wantCarry: 2420},
		{name: "not dropped on the mount", racao: 2420, mountHP: 100, feed: 10, destPos: 6, wantHP: 100, wantFeed: 10, wantCarry: 2420},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				d.itemVolatiles = map[int]int{2420: volRacao, 2421: volRacao}
				s, e := w.SessionByName("Hero")
				e.Carry = [world.MaxCarry]world.Item{}
				e.Carry[0] = world.Item{Index: tt.racao}
				e.Equip[mountEquipSlot] = world.Item{Index: 2330}
				setMountHP(&e.Equip[mountEquipSlot], tt.mountHP)
				e.Equip[mountEquipSlot].Effects[2].Effect = tt.feed

				body := protocol.MsgUseItemBody{SourType: world.ItemPlaceCarry, SourPos: 0, DestType: world.ItemPlaceEquip, DestPos: tt.destPos}
				d.useItem(w, s, protocol.Header{}, body.Encode())

				m := e.Equip[mountEquipSlot]
				if mountHP(m) != tt.wantHP || m.Effects[2].Effect != tt.wantFeed {
					t.Errorf("mount hp/feed = %d/%d, want %d/%d", mountHP(m), m.Effects[2].Effect, tt.wantHP, tt.wantFeed)
				}
				if e.Carry[0].Index != tt.wantCarry {
					t.Errorf("Carry[0] = %d, want %d", e.Carry[0].Index, tt.wantCarry)
				}
			})
		})
	}
}
