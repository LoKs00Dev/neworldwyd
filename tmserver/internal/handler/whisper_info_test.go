package handler

import (
	"strings"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
)

// "/<nick>" with no text shows the player's info and /snd message
// (_MSG_MessageWhisper.cpp:1616-1646).
func TestEmptyWhisperShowsPlayerInfo(t *testing.T) {
	d, w, _ := startCityTax(t)
	runInLoop(t, w, func() {
		s, e := w.SessionByName("Hero")
		e.Guild = 7
		w.SetGuildName(7, "LIVESBR")
		body := protocol.MsgWhisperBody{String: make([]byte, 128)}
		copy(body.MobName[:], "Hero")
		for _, tc := range []struct {
			snd  string
			want uint32
		}{{"", 1}, {"volto ja", 2}} {
			e.Snd = tc.snd
			before := w.SentOfType(s, protocol.MsgMessagePanel)
			d.messageWhisper(w, s, protocol.Header{}, body.Encode())
			if got := w.SentOfType(s, protocol.MsgMessagePanel) - before; got != tc.want {
				t.Errorf("snd %q: %d panels, want %d", tc.snd, got, tc.want)
			}
		}
		if got, want := d.playerInfoLine(w, e), "Hero Cidadania: 0 / Fama: 0 [LIVESBR]"; got != want {
			t.Errorf("line = %q, want %q", got, want)
		}
		w.SetGuildSubName(7, 7, "Aguias")
		for name, ok := range map[string]bool{"Aguias": true, "": false, "a b": false, "\xc1guia": false, "abcdefghijklmnopq": false} {
			if validSubGuildName(name) != ok {
				t.Errorf("validSubGuildName(%q) = %v, want %v", name, !ok, ok)
			}
		}
		for level, want := range map[uint8]string{6: "[LIVESBR - Sublider]", 7: "[LIVESBR - Aguias]", 8: "[LIVESBR - Sublider]", guildLeaderLevel: "[LIVESBR]"} {
			e.GuildLevel = level
			if got := d.playerInfoLine(w, e); !strings.HasSuffix(got, want) {
				t.Errorf("level %d: line = %q, want suffix %q", level, got, want)
			}
		}
	})
}
