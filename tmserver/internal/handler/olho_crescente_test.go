package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestUseOlhoCrescente(t *testing.T) {
	const item = 481
	addr, d, w, _ := startKefraServer(t, perzenDB(item))
	c := enterWorld(t, addr)
	defer c.Close()

	tests := []struct {
		name        string
		classMaster uint8
		wantGain    int64
		wantCarry   int16
	}{
		{name: "mortal gains 2500", classMaster: classMasterMortal, wantGain: olhoCrescenteExp},
		{name: "arch gets nothing", classMaster: classMasterArch, wantCarry: item},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				d.itemVolatiles = map[int]int{item: volOlhoCrescente}
				s, e := w.SessionByName("Hero")
				e.ClassMaster = tt.classMaster
				e.Carry = [world.MaxCarry]world.Item{}
				e.Carry[0] = world.Item{Index: item}
				before := e.Exp

				body := protocol.MsgUseItemBody{SourType: world.ItemPlaceCarry, SourPos: 0}
				d.useItem(w, s, protocol.Header{}, body.Encode())

				if got := e.Exp - before; got != tt.wantGain {
					t.Errorf("exp gain = %d, want %d", got, tt.wantGain)
				}
				if e.Carry[0].Index != tt.wantCarry {
					t.Errorf("Carry[0] = %d, want %d", e.Carry[0].Index, tt.wantCarry)
				}
			})
		})
	}
}
