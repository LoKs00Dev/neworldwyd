package handler

import (
	"os"
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Noatum war, Sundays 21:00 (owner's decision; GuildProcess, Server.cpp:6779):
// announced at :00-:04, open at :06-:09 with the castle doors locked behind GATE
// mobs, closing at :51 and over at :56.
func TestCastleWarSchedule(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()

	gate, err := os.ReadFile("../../../Release/TMsrv/run/npc/Gate")
	if err != nil {
		t.Fatal(err)
	}
	runInLoop(t, w, func() {
		d.cfg.CastleGateMob = gate
		d.itemEffects = map[int][]content.BaseEffect{773: {{Eff: efKeyID, Val: 15}}}
		for i := 1; i <= 39; i++ {
			w.SeedWorldItem(world.Item{Index: 773}, 1100+int16(i), 1700, world.StateOpen)
		}
		at := func(day, minute int) {
			d.now = func() time.Time { return time.Date(2026, 12, day, castleWarHour, minute, 0, 0, time.UTC) }
			d.tickCastleWar(w)
		}
		at(5, 0) // Saturday
		if d.castleWar.state != 0 {
			t.Fatal("war announced on a Saturday")
		}
		mobs := func() (n int) {
			w.ForEachMob(func(_ int, e *world.Entity) {
				if mobFace(e) == itemCastleGateMob {
					n++
				}
			})
			return n
		}
		for _, step := range []struct {
			minute int
			state  uint8
		}{{0, 1}, {5, 1}, {6, 2}, {50, 2}, {51, 3}, {55, 3}} {
			at(6, step.minute)
			if d.castleWar.state != step.state {
				t.Fatalf("21:%02d: state %d, want %d", step.minute, d.castleWar.state, step.state)
			}
		}
		if w.GroundItem(36).State != world.StateLocked || w.GroundItem(39).State != world.StateLocked || w.GroundItem(35).State != world.StateOpen {
			t.Error("castle doors 36-39 not locked")
		}
		if n := mobs(); n != 4 {
			t.Fatalf("%d GATE mobs, want one per door", n)
		}

		// A slain GATE mob opens its door.
		d.castleGateKilled(w, &world.Entity{X: 1137, Y: 1700, Template: gate})
		if w.GroundItem(37).State != world.StateOpen {
			t.Error("door 37 still locked after its GATE died")
		}

		at(6, 56)
		if d.castleWar.state != 0 || w.GroundItem(36).State != world.StateOpen {
			t.Errorf("after the war: state %d door %d", d.castleWar.state, w.GroundItem(36).State)
		}
	})
}

// A guild leader whose guild holds a city takes Noatum after more than 22 altar
// passes (RegenMob, Server.cpp:4818-4867); dying on the altar only moves away.
func TestCastleAltar(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()

	runInLoop(t, w, func() {
		s, e := w.SessionByName("Hero")
		d.castleWar.state = 2
		d.guildZones[0].ChargeGuild = 5
		d.guildZones[guildNoatum].ChargeGuild = 7
		e.Guild, e.GuildLevel, e.Clan = 5, 8, 7
		w.SetEntityPos(s.Conn, castleAltarX, castleAltarY)

		d.chargeAltar(w, s, e)
		if s.CastleStatus != 0 {
			t.Fatal("a non-leader charged the altar")
		}
		e.GuildLevel = 9
		for i := 0; i < altarChargeTicks; i++ {
			d.chargeAltar(w, s, e)
		}
		if d.guildZones[guildNoatum].ChargeGuild != 7 {
			t.Fatal("altar taken too early")
		}
		d.chargeAltar(w, s, e)
		if z := d.guildZones[guildNoatum]; z.ChargeGuild != 5 || z.Clan != 7 || d.castleWar.state != 0 {
			t.Errorf("after the charge: Noatum %+v, war state %d", z, d.castleWar.state)
		}

		d.castleWar.state = 2
		w.SetEntityPos(s.Conn, castleAltarX, castleAltarY)
		if !d.castleAltarDeath(w, s, e) || e.X != 1066 || e.Y != 1717 {
			t.Errorf("altar death moved to %d,%d", e.X, e.Y)
		}
		if d.castleAltarDeath(w, s, e) {
			t.Error("death off the altar was caught")
		}
	})
}

// /gm noatum jumps the war to a step at any hour; a bad step changes nothing.
func TestGMCastleWar(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()

	runInLoop(t, w, func() {
		s, _ := w.SessionByName("Hero")
		for _, step := range []struct {
			arg   string
			state uint8
		}{{"abrir", 2}, {"xyz", 2}, {"", 2}, {"fechar", 3}, {"fim", 0}, {"anunciar", 1}} {
			d.gmCastleWar(w, s, step.arg)
			if d.castleWar.state != step.state {
				t.Errorf("/gm noatum %q: state %d, want %d", step.arg, d.castleWar.state, step.state)
			}
		}
	})
}
