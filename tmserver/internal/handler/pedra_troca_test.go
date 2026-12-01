package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestPedraTrocaLogoutRefreshesList: logging out with a Pedra da Troca in
// Equip[13] re-sends the selection list (dbServer swaps the names on read).
func TestPedraTrocaLogoutRefreshesList(t *testing.T) {
	for _, tt := range []struct {
		name  string
		equip int16
		want  bool
	}{{"maior", pedraTrocaMaior, true}, {"menor", pedraTrocaMenor, true}, {"none", 0, false}} {
		t.Run(tt.name, func(t *testing.T) {
			db := perzenDB(0)
			db.loadResult.Equip[pedraTrocaSlot] = world.Item{Index: tt.equip}
			addr, stop := startServerClockVol(t, db, nil)
			defer stop()
			c := enterWorld(t, addr)
			defer c.Close()
			drainRaw(t, c)
			send(t, c, protocol.MsgCharacterLogout, nil)
			expect(t, c, protocol.MsgCNFCharacterLogout)
			if tt.want {
				expect(t, c, protocol.MsgCNFNewCharacter)
			} else {
				expectNothing(t, c, "logout without stone")
			}
		})
	}
}
