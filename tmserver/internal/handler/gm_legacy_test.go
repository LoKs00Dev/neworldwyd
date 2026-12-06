package handler

import (
	"bytes"
	"slices"
	"testing"
	"time"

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

// TestLegacyGMEventSetters covers +createkefra, +soul and +gtorrehour.
func TestLegacyGMEventSetters(t *testing.T) {
	d, w, s, e := startOnePlayer(t)
	runInLoop(t, w, func() {
		w.SetKefraState(world.KefraState{Defeated: true, Revision: 1, NextSpawnUnix: 1 << 40})
		d.expEvents.KefraLive = true // legacy name: true means defeated
		for _, line := range []string{"createkefra", "soul 3", "gtorrehour 5"} {
			d.runLegacyGM(w, s, line)
		}
		if st, _ := w.KefraState(); st.Defeated || st.Revision < 2 || d.expEvents.KefraLive {
			t.Errorf("createkefra: state %+v defeated flag %v", st, d.expEvents.KefraLive)
		}
		if e.Soul != 3 {
			t.Errorf("soul = %d, want 3", e.Soul)
		}
		if d.events.tower.Hour != 5 {
			t.Errorf("tower hour = %d, want 5", d.events.tower.Hour)
		}
	})
}

// TestGMMuteChat covers /gm +mute <name>: the victim's public chat is refused with
// _NN_No_Speak, and a second +mute lifts it (imple.cpp:1517, _MSG_MessageChat.cpp:175).
func TestGMMuteChat(t *testing.T) {
	addr, stop, _ := startServerClock(t, gmDB())
	defer stop()
	mod := enterWorldAs(t, addr, "mod")
	defer mod.Close()
	victim := enterWorldAs(t, addr, "victim")
	defer victim.Close()

	gmFrame(t, mod, "+mute Victim")
	if got := cstr(expect(t, mod, protocol.MsgMessagePanel)); got != "MUTE" {
		t.Fatalf("mod panel = %q, want MUTE", got)
	}
	if got := cstr(expect(t, victim, protocol.MsgMessagePanel)); got != chatProhibition {
		t.Fatalf("victim panel = %q, want %q", got, chatProhibition)
	}
	chatFrame(t, victim, "hello")
	if got := cstr(expect(t, victim, protocol.MsgMessagePanel)); got != noSpeak {
		t.Fatalf("muted chat panel = %q, want %q", got, noSpeak)
	}

	gmFrame(t, mod, "+mute Victim") // toggles back
	expect(t, mod, protocol.MsgMessagePanel)
	expect(t, victim, protocol.MsgMessagePanel)
	chatFrame(t, victim, "hello")
	expect(t, mod, protocol.MsgMessageChat)
}

// TestGMChiefNotice: +chiefnotice reaches guild leaders (GuildLevel 9) only
// (SendNoticeChief, SendFunc.cpp:156).
func TestGMChiefNotice(t *testing.T) {
	db := gmDB()
	db.loads[23] = world.CharacterState{Slot: 0, Name: "Victim", Level: 10, X: 5, Y: 5, HP: 1000, MaxHP: 1000, GuildID: 5, GuildLevel: 9}
	addr, stop, _ := startServerClock(t, db)
	defer stop()
	mod := enterWorldAs(t, addr, "mod")
	defer mod.Close()
	leader := enterWorldAs(t, addr, "victim")
	defer leader.Close()
	plain := enterWorldAs(t, addr, "player")
	defer plain.Close()

	gmFrame(t, mod, "+chiefnotice reuniao agora")
	if got := cstr(expect(t, leader, protocol.MsgMessagePanel)); got != "reuniao agora" {
		t.Fatalf("leader panel = %q", got)
	}
	if got := cstr(expect(t, mod, protocol.MsgMessagePanel)); got != "CHIEFNOTICE" {
		t.Fatalf("mod panel = %q", got)
	}
	if ty, _, ok := readMaybe(t, plain); ok && ty == protocol.MsgMessagePanel {
		t.Fatal("a non-leader got the chief notice")
	}
}

// TestLegacyGMSettings covers the runtime settings and spawn/gift commands of
// imple.cpp (+generate, +gift, +dropitem, +maxnightmare, +partydif,
// +statsapphire, +guildday, +guildhour).
func TestLegacyGMSettings(t *testing.T) {
	d, w, s, e := startOnePlayer(t)
	runInLoop(t, w, func() {
		w.RegisterGenerators([]*world.Generator{nil, {LeaderTmpl: npcTemplate(t, "Shaman"), MaxNumMob: 1, MinGroup: 1, MaxGroup: 1, SegX: [5]int16{900}, SegY: [5]int16{900}}})
		for _, line := range []string{
			"dropitem 1", "maxnightmare 7", "partydif 5", "statsapphire 10", "statsapphire 99",
			"guildday 3", "guildhour 18", "guildhour 30", "generate 1", "gift " + e.Name + " 413 61 5",
			"set potiondelay 500", "set potiondelay -1",
		} {
			d.runLegacyGM(w, s, line)
		}
		if d.potionDelay != 500 {
			t.Errorf("potiondelay = %d, want 500", d.potionDelay)
		}
		if !d.cfg.DropItem || d.cfg.MaxNightmare != 7 || d.partyDif != 5 || d.statSapphire != 10 {
			t.Errorf("settings: drop %v nightmare %d partydif %d sapphire %d", d.cfg.DropItem, d.cfg.MaxNightmare, d.partyDif, d.statSapphire)
		}
		if d.guildWarDay != time.Wednesday || d.guildWarHour != 18 {
			t.Errorf("guild war = %v %dh, want Wednesday 18h", d.guildWarDay, d.guildWarHour)
		}
		var near bool
		w.ForEachMob(func(_ int, m *world.Entity) {
			near = near || m.GenIndex == 1 && mobDistance(m.X, m.Y, e.X, e.Y) <= 3
		})
		if !near {
			t.Error("generate: no mob of generator 1 next to the GM")
		}
		want := world.Item{Index: 413}
		want.Effects[0] = world.Effect{Effect: 61, Value: 5}
		if !slices.Contains(e.Carry[:], want) {
			t.Errorf("gift: %+v not in carry", want)
		}
	})
}
