package handler

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestRelocate(t *testing.T) {
	tests := []struct {
		name    string
		party   bool
		medal   int16
		tLevel  int32
		wantMsg string // "" = teleported
	}{
		{"party with medal", true, 522, 40, ""},
		{"not in party", false, 522, 50, msgOnlyToPartyOrGuild},
		{"no medal", true, 0, 50, msgDidntLearnSummonSkill},
		{"target too high", true, 509, 200, msgTooHighLevel},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := chatDB()
			st := db.loads[7]
			st.Equip[12] = world.Item{Index: tc.medal}
			db.loads[7] = st
			addr, _, w, _ := startKefraServer(t, db)
			a := enterWorldAs(t, addr, "tester")
			defer a.Close()
			b := enterWorldAs(t, addr, "tradeb")
			defer b.Close()
			runInLoop(t, w, func() {
				as, ae := w.SessionByName("Hero")
				_, be := w.SessionByName("HeroB")
				ae.Level, be.Level = 10, tc.tLevel
				be.X, be.Y = 2100, 2100
				if tc.party {
					be.Leader = as.Conn
				}
			})
			drainRaw(t, a)
			drainRaw(t, b)

			whisperFrame(t, a, "relo", "HeroB")
			if tc.wantMsg != "" {
				if p := expect(t, a, protocol.MsgMessagePanel); !bytes.Contains(p, []byte(tc.wantMsg)) {
					t.Fatalf("panel = %q, want %q", p, tc.wantMsg)
				}
				return
			}
			expect(t, a, protocol.MsgAction)
			if p := expect(t, b, protocol.MsgMessagePanel); !bytes.Contains(p, []byte(fmt.Sprintf(msgRelocateToYou, "Hero"))) {
				t.Errorf("target notice = %q", p)
			}
		})
	}
}
