package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestMountFamily(t *testing.T) {
	tests := []struct{ off, want int }{
		{0, 0}, {2, 0}, {3, 1}, {7, 2}, {8, 1}, {12, 2}, {13, 3}, {16, 6}, {18, 4},
		{21, 5}, {24, 2}, {25, 4}, {26, 26}, {-3, -3},
	}
	for _, tt := range tests {
		if got := mountFamily(tt.off); got != tt.want {
			t.Errorf("mountFamily(%d) = %d, want %d", tt.off, got, tt.want)
		}
	}
}

// TestUseMountItems checks the Catalisador and Restaurador blocks
// (_MSG_UseItem.cpp:5013-5185) through the real route.
func TestUseMountItems(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(catalisadorBase))
	c := enterWorld(t, addr)
	defer c.Close()

	tests := []struct {
		name      string
		item      int16
		mount     world.Item
		destPos   int32
		wantIndex int16
		check     func(t *testing.T, m world.Item)
		wantUsed  bool
	}{
		{
			name: "catalisador grows the baby", item: catalisadorBase, destPos: 14,
			mount:     world.Item{Index: 2333, Effects: [3]world.Effect{{Effect: 100}, {Effect: 40, Value: 7}, {Effect: 50, Value: 9}}},
			wantIndex: 2363, wantUsed: true,
			check: func(t *testing.T, m world.Item) {
				if m.Effects[1].Effect != 0 || m.Effects[1].Value < 40 || m.Effects[1].Value >= 60 || m.Effects[2].Value != 0 {
					t.Errorf("adult effects = %+v, want {0, 40..59} and eff2 value 0", m.Effects)
				}
			},
		},
		{
			name: "catalisador of another family", item: catalisadorBase + 1, destPos: 14,
			mount: world.Item{Index: 2333}, wantIndex: 2333,
		},
		{
			name: "catalisador off the mount slot", item: catalisadorBase, destPos: 6,
			mount: world.Item{Index: 2333}, wantIndex: 2333,
		},
		{
			name: "restaurador raises the adult", item: restauradorBase, destPos: 14,
			mount:     world.Item{Index: 2363, Effects: [3]world.Effect{{Effect: 100}, {Value: 20}}},
			wantIndex: 2363, wantUsed: true,
			check: func(t *testing.T, m world.Item) {
				if v := m.Effects[1].Value; v != 21 && v != 22 {
					t.Errorf("value = %d, want 21 or 22", v)
				}
			},
		},
		{
			name: "restaurador at 50 refused", item: restauradorBase, destPos: 14,
			mount:     world.Item{Index: 2363, Effects: [3]world.Effect{{Effect: 100}, {Value: 50}}},
			wantIndex: 2363,
			check: func(t *testing.T, m world.Item) {
				if m.Effects[1].Value != 50 {
					t.Errorf("value changed to %d", m.Effects[1].Value)
				}
			},
		},
		{
			name: "restaurador on a dead mount refused", item: restauradorBase, destPos: 14,
			mount: world.Item{Index: 2363, Effects: [3]world.Effect{{}, {Value: 20}}}, wantIndex: 2363,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				d.itemVolatiles = map[int]int{}
				for i := range 7 {
					d.itemVolatiles[catalisadorBase+i] = volCatalisador
					d.itemVolatiles[restauradorBase+i] = volRestaurador
				}
				s, e := w.SessionByName("Hero")
				e.Carry = [world.MaxCarry]world.Item{}
				e.Carry[0] = world.Item{Index: tt.item}
				e.Equip[mountEquipSlot] = tt.mount

				body := protocol.MsgUseItemBody{SourType: world.ItemPlaceCarry, SourPos: 0, DestType: world.ItemPlaceEquip, DestPos: tt.destPos}
				d.useItem(w, s, protocol.Header{}, body.Encode())

				m := e.Equip[mountEquipSlot]
				if m.Index != tt.wantIndex {
					t.Errorf("mount index = %d, want %d", m.Index, tt.wantIndex)
				}
				if tt.check != nil {
					tt.check(t, m)
				}
				if used := e.Carry[0].Index == 0; used != tt.wantUsed {
					t.Errorf("item consumed = %v, want %v", used, tt.wantUsed)
				}
			})
		})
	}
}
