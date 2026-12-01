package handler

import (
	"bytes"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestLegacyGMSyntax covers the original "/gm +cmd" syntax (imple.cpp).
func TestLegacyGMSyntax(t *testing.T) {
	addr, _, w, _ := startKefraServer(t, gmDB())
	c := enterWorldAs(t, addr, "mod")
	defer c.Close()
	p := enterWorldAs(t, addr, "player")
	defer p.Close()

	for _, line := range []string{
		"+set coin 12345", "+set str 77", "+set level 5", "+set item 1234 43 9 0 0 0 0",
		"+set skillbonus 9", "+cp 150", "+teleport 20 15",
	} {
		gmFrame(t, c, line)
	}
	gmFrame(t, p, "+set coin 999") // a plain player is silently refused
	gmFrame(t, c, "+bogus")
	for {
		pl := expect(t, c, protocol.MsgMessagePanel)
		if bytes.Contains(pl, []byte(gmLegacyHelp)) {
			break
		}
	}
	runInLoop(t, w, func() {
		_, e := w.SessionByName("Mod")
		if e.Coin != 12345 || e.BaseStr != 77 || e.Level != 5 || e.SkillBonus != 9 || e.PKPoint != 150 {
			t.Errorf("coin=%d str=%d level=%d skill=%d cp=%d", e.Coin, e.BaseStr, e.Level, e.SkillBonus, e.PKPoint)
		}
		if want := (world.Item{Index: 1234, Effects: [3]world.Effect{{Effect: 43, Value: 9}}}); e.Carry[0] != want {
			t.Errorf("carry[0] = %+v, want %+v", e.Carry[0], want)
		}
		if e.X != 20*128+64 || e.Y != 15*128+64 {
			t.Errorf("teleport pos = %d,%d", e.X, e.Y)
		}
		if _, pe := w.SessionByName("Player"); pe.Coin == 999 {
			t.Error("player ran a GM command")
		}
	})
}

// TestLegacyGMSetDouble: "+set double 1" turns DOUBLEMODE on, "+set double 0" off.
func TestLegacyGMSetDouble(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, gmDB())
	c := enterWorldAs(t, addr, "mod")
	defer c.Close()
	for _, tc := range []struct {
		line string
		want bool
	}{{"+set double 1", true}, {"+set double 0", false}} {
		gmFrame(t, c, tc.line)
		if pl := expect(t, c, protocol.MsgMessagePanel); !bytes.Contains(pl, []byte("SET DOUBLEMODE")) {
			t.Fatalf("%s: panel %q", tc.line, pl)
		}
		runInLoop(t, w, func() {
			if d.expEvents.DoubleMode != tc.want {
				t.Errorf("%s: DoubleMode = %v", tc.line, d.expEvents.DoubleMode)
			}
		})
	}
}
