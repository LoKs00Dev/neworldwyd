package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

const itemPergaminhoPerdao = 3343

// TestUsePergaminhoPerdao checks _MSG_UseItem.cpp:3864-3887 through the real
// EF_VOLATILE route: CP back to 75 (PKPoint 150) from any value, one unit used.
func TestUsePergaminhoPerdao(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(itemPergaminhoPerdao))
	c := enterWorld(t, addr)
	defer c.Close()

	tests := []struct {
		name      string
		pk        uint8
		amount    uint8
		wantCarry int16
	}{
		{name: "chaotic player", pk: 10},
		{name: "already at max", pk: pkPointMax},
		{name: "a stack loses one unit", pk: 60, amount: 3, wantCarry: itemPergaminhoPerdao},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				d.itemVolatiles = map[int]int{itemPergaminhoPerdao: volPergaminhoPerdao}
				s, e := w.SessionByName("Hero")
				e.PKPoint = tt.pk
				e.Carry = [world.MaxCarry]world.Item{}
				e.Carry[0] = world.Item{Index: itemPergaminhoPerdao}
				if tt.amount != 0 {
					e.Carry[0].Effects[0] = world.Effect{Effect: efAmount, Value: tt.amount}
				}

				body := protocol.MsgUseItemBody{SourType: world.ItemPlaceCarry, SourPos: 0}
				d.useItem(w, s, protocol.Header{}, body.Encode())

				if e.PKPoint != pkPointMax {
					t.Errorf("PKPoint = %d, want %d", e.PKPoint, pkPointMax)
				}
				if e.Carry[0].Index != tt.wantCarry {
					t.Errorf("Carry[0] = %d, want %d", e.Carry[0].Index, tt.wantCarry)
				}
				if tt.amount != 0 && e.Carry[0].Effects[0].Value != tt.amount-1 {
					t.Errorf("amount = %d, want %d", e.Carry[0].Effects[0].Value, tt.amount-1)
				}
			})
		})
	}
}

func TestUseFogos(t *testing.T) {
	const item = 1728
	addr, d, w, _ := startKefraServer(t, perzenDB(item))
	c := enterWorld(t, addr)
	defer c.Close()
	runInLoop(t, w, func() {
		d.itemVolatiles = map[int]int{item: volFogos}
		s, e := w.SessionByName("Hero")
		e.Carry = [world.MaxCarry]world.Item{}
		e.Carry[0] = world.Item{Index: item, Effects: [3]world.Effect{{Effect: efAmount, Value: 2}}}

		body := protocol.MsgUseItemBody{SourType: world.ItemPlaceCarry, SourPos: 0}
		d.useItem(w, s, protocol.Header{}, body.Encode())

		if e.Carry[0].Index != item || e.Carry[0].Effects[0].Value != 1 {
			t.Errorf("Carry[0] = %+v, want one firework left", e.Carry[0])
		}
	})
}
