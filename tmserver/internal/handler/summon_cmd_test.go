package handler

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
)

// /summon brings a party member to a Foema that learned the summon skill
// (_MSG_MessageWhisper.cpp:934-1040).
func TestSummonCommand(t *testing.T) {
	for _, tc := range []struct {
		name    string
		party   bool
		class   uint8
		learned int32
		wantMsg string // "" = summoned
	}{
		{"foema with skill", true, 1, reloSummonSkill, ""},
		{"not in party", false, 1, reloSummonSkill, msgOnlyToPartyOrGuild},
		{"not a foema", true, 0, reloSummonSkill, msgDidntLearnSummonSkill},
		{"skill not learned", true, 1, 0, msgDidntLearnSummonSkill},
	} {
		t.Run(tc.name, func(t *testing.T) {
			addr, _, w, _ := startKefraServer(t, chatDB())
			a := enterWorldAs(t, addr, "tester")
			defer a.Close()
			b := enterWorldAs(t, addr, "tradeb")
			defer b.Close()
			runInLoop(t, w, func() {
				as, ae := w.SessionByName("Hero")
				bs, be := w.SessionByName("HeroB")
				ae.Level, be.Level = 10, 10
				ae.Class, ae.LearnedSkill = tc.class, tc.learned
				w.SetEntityPos(as.Conn, 2100, 2100)
				w.SetEntityPos(bs.Conn, 2140, 2140)
				if tc.party {
					be.Leader = as.Conn
				}
			})
			drainRaw(t, a)
			drainRaw(t, b)

			whisperFrame(t, a, "summon", "HeroB")
			if tc.wantMsg != "" {
				if p := expect(t, a, protocol.MsgMessagePanel); !bytes.Contains(p, []byte(tc.wantMsg)) {
					t.Fatalf("panel = %q, want %q", p, tc.wantMsg)
				}
				return
			}
			expect(t, b, protocol.MsgAction)
			if p := expect(t, b, protocol.MsgMessagePanel); !bytes.Contains(p, []byte(fmt.Sprintf(msgSummonedBy, "Hero"))) {
				t.Errorf("target notice = %q", p)
			}
			runInLoop(t, w, func() {
				_, be := w.SessionByName("HeroB")
				if abs(int(be.X)-2100) > 2 || abs(int(be.Y)-2100) > 2 {
					t.Errorf("target at %d,%d, want next to 2100,2100", be.X, be.Y)
				}
			})
		})
	}
}

// /online counts the characters in play (_MSG_MessageWhisper.cpp:611).
func TestOnlineCommand(t *testing.T) {
	addr, _, _, _ := startKefraServer(t, chatDB())
	a := enterWorldAs(t, addr, "tester")
	defer a.Close()
	b := enterWorldAs(t, addr, "tradeb")
	defer b.Close()
	drainRaw(t, a)

	whisperFrame(t, a, "online", "")
	if p := expect(t, a, protocol.MsgMessagePanel); !bytes.Contains(p, []byte("Somos 2 jogadore(s) online.")) {
		t.Fatalf("panel = %q", p)
	}
}
