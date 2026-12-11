package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
)

// TestChangeCitySetsLastCity: _MSG_ChangeCity stores the server-side village of
// the player (_MSG_ChangeCity.cpp, BASE_GetVillage); outside a town it is ignored.
func TestChangeCitySetsLastCity(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, tradeDB())
	c := enterWorldAs(t, addr, "tester")
	defer c.Close()
	runInLoop(t, w, func() {
		s, e := w.SessionByName("Hero")
		if s == nil {
			t.Fatal("player not in world")
		}
		e.LastCity = 0
		w.SetEntityPos(s.Conn, 2494, 1707) // inside Azran (1)
		d.changeCity(w, s, protocol.Header{}, nil)
		if e.LastCity != 1 {
			t.Errorf("LastCity in Azran = %d, want 1", e.LastCity)
		}
		w.SetEntityPos(s.Conn, 5, 5) // no village
		d.changeCity(w, s, protocol.Header{}, nil)
		if e.LastCity != 1 {
			t.Errorf("LastCity outside towns = %d, want 1 kept", e.LastCity)
		}
	})
}
