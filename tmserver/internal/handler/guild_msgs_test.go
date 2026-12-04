package handler

import (
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
)

// Guild refusals that the legacy tells the player (_MSG_InviteGuild.cpp:59-63,
// _MSG_MessageWhisper.cpp:97-111, 320-352, 912; DoDeprivate, Server.cpp:8714).
func TestGuildRefusalPanels(t *testing.T) {
	d, w, _ := startCityTax(t)
	runInLoop(t, w, func() {
		s, e := w.SessionByName("Hero")
		panel := func(name string, f func()) {
			before := w.SentOfType(s, protocol.MsgMessagePanel)
			f()
			if got := w.SentOfType(s, protocol.MsgMessagePanel) - before; got != 1 {
				t.Errorf("%s: %d panels, want 1", name, got)
			}
		}
		d.now = func() time.Time { return time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC) } // Sunday
		e.Guild, e.GuildLevel = 7, guildLeaderLevel
		panel("invite on sunday", func() {
			d.inviteGuild(w, s, protocol.Header{}, protocol.EncodeStandardParm2(2, 0))
		})
		panel("index", func() { d.guildIndex(w, s) })
		e.GuildLevel = 0
		panel("index not leader", func() { d.guildIndex(w, s) })
		panel("summonguild without rank", func() { d.summonGuild(w, s) })
	})
}
