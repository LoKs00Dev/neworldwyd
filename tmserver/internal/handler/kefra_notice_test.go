package handler

import (
	"bytes"
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Defeating Kefra announces the killer's guild (_SN_End_Khepra); a guildless
// killer is announced by nick (user's choice; the legacy printed "CdK").
func TestKefraDefeatNotice(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	runInLoop(t, w, func() {
		s, _ := w.SessionByName("Hero")
		st, _ := w.KefraState()
		st.Defeated = false
		w.SetKefraState(st)
		d.kefraMobKilled(w, &world.Entity{GenIndex: world.KefraBossGenIndex}, w.Entity(s.Conn))
	})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, payload, ok := readMaybeHeaderRaw(t, c); ok && bytes.Contains(payload, []byte("Hero derrotou Kefra!")) {
			return
		}
	}
	t.Fatal("no Kefra defeat notice with the killer's nick")
}
