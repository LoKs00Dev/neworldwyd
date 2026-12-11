package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
)

// "@@" is the kingdom channel and "@" the citizen channel
// (_MSG_MessageWhisper.cpp:1516-1560).
func TestKingdomAndCitizenChat(t *testing.T) {
	addr, _, w, _ := startKefraServer(t, tradeDB())
	a := enterWorldAs(t, addr, "tester")
	defer a.Close()
	b := enterWorldAs(t, addr, "tradeb")
	defer b.Close()

	for _, tc := range []struct {
		name  string
		text  string
		clanB uint8
		off   bool // listener turned kingdomchat off
		want  bool
	}{
		{"kingdom, same clan", "@@ola", 7, false, true},
		{"kingdom, other clan", "@@ola", 8, false, false},
		{"kingdom, turned off", "@@ola", 7, true, false},
		{"citizen ignores clan and toggle", "@ola", 8, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				sa, ea := w.Session(1), w.Entity(1)
				sb, eb := w.Session(2), w.Entity(2)
				ea.Clan, eb.Clan = 7, tc.clanB
				sa.LastShout, sb.KingChat = 0, tc.off
			})
			drainRaw(t, a)
			drainRaw(t, b)
			whisperFrame(t, a, "", tc.text)
			h, p, ok := readMaybeHeader(t, b)
			if !tc.want {
				if ok {
					t.Fatalf("listener received %#x, want nothing", h.Type)
				}
				return
			}
			if !ok || h.Type != protocol.MsgMessageWhisper {
				t.Fatalf("got %#x ok=%v, want the channel line", h.Type, ok)
			}
			var body protocol.MsgWhisperBody
			if err := body.Decode(p); err != nil {
				t.Fatal(err)
			}
			if got := cstr(body.MobName[:]); got != "Hero" {
				t.Errorf("MobName = %q, want the speaker", got)
			}
		})
	}

	t.Run("second line inside 3s is refused", func(t *testing.T) {
		runInLoop(t, w, func() {
			s := w.Session(1)
			s.LastShout = w.Now()
		})
		drainRaw(t, a)
		drainRaw(t, b)
		whisperFrame(t, a, "", "@spam")
		if ty, _, ok := readMaybe(t, b); ok {
			t.Fatalf("listener received %#x, want nothing", ty)
		}
	})
}
