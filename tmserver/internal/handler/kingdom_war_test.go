package handler

import (
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestKingdomWarSchedule(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(481))
	c := enterWorld(t, addr)
	defer c.Close()

	runInLoop(t, w, func() {
		at := func(day, hour, minute int) {
			d.now = func() time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC) }
			d.tickCount = weatherTickPeriod
			d.tickKingdomWar(w)
		}
		d.expEvents.NewbieEvent = false
		at(1, kingdomWarHour, 0)
		if d.rvr.state != 0 {
			t.Fatal("war ran without the newbie event")
		}
		d.expEvents.NewbieEvent = true
		at(5, kingdomWarHour, 0) // Saturday
		at(1, kingdomWarHour-1, 0)
		at(1, kingdomWarHour, 6) // too late to announce
		if d.rvr.state != 0 {
			t.Fatalf("state = %d outside the window", d.rvr.state)
		}
		d.rvr.points = [2]int16{9, 9}
		for _, step := range []struct {
			minute int
			state  uint8
			status bool
		}{{0, 1, false}, {4, 1, false}, {5, 2, true}, {29, 3, true}, {33, 3, true}, {34, 0, false}} {
			at(1, kingdomWarHour, step.minute)
			if d.rvr.state != step.state || d.rvr.status() != step.status {
				t.Errorf("minute %d: state %d status %v, want %d %v", step.minute, d.rvr.state, d.rvr.status(), step.state, step.status)
			}
		}
		if d.rvr.points != ([2]int16{}) {
			t.Errorf("points after the war = %v", d.rvr.points)
		}
	})
}

func TestKingdomWarTowerRespawnAndPortal(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(481))
	c := enterWorld(t, addr)
	defer c.Close()

	runInLoop(t, w, func() {
		s, e := w.SessionByName("Hero")
		d.rvr = kingdomWar{state: 2}

		// A destroyed tower comes back full and scores 25 for the other side.
		tower := &world.Entity{ID: world.MaxUser + 1, GenIndex: world.KingdomWarBlueTower, MaxHP: 500}
		w.SetEntityPos(s.Conn, 1800, 1800)
		e.Clan = clanHekalotia
		if !d.kingdomTowerKilled(w, tower) || tower.HP != 500 || d.rvr.points != ([2]int16{0, 25}) {
			t.Errorf("tower: hp %d points %v", tower.HP, d.rvr.points)
		}
		if e.X < 1754 || e.X > 1757 || e.Y < 1971 || e.Y > 1990 {
			t.Errorf("tower teleport = %d,%d", e.X, e.Y)
		}
		if d.kingdomTowerKilled(w, &world.Entity{GenIndex: 1}) {
			t.Error("ordinary mob treated as a war tower")
		}

		// Slain by the rival kingdom inside the war box: back to base with 2 HP.
		w.SetEntityPos(s.Conn, 1150, 2000)
		e.HP = 0
		d.kingdomWarRespawn(w, s, e)
		if e.HP != 2 || e.X < 1061 || e.X > 1062 || e.Y < 2129 || e.Y > 2130 || d.rvr.points[0] != 1 {
			t.Errorf("respawn: hp %d at %d,%d points %v", e.HP, e.X, e.Y, d.rvr.points)
		}

		// Kill points count only in the legacy scoring rectangle during the war.
		killer := &world.Entity{Clan: clanAkelonia, X: 1800, Y: 1800}
		victim := &world.Entity{Clan: clanHekalotia, X: 1800, Y: 1800}
		d.kingdomWarKillPoint(killer, victim)
		if d.rvr.points[1] != 26 {
			t.Errorf("kill point: %v", d.rvr.points)
		}

		// The Noatum gate leads to the clan base during the war, the desert otherwise.
		e.Clan = clanAkelonia
		counters := w.SentOfType(s, protocol.MsgMobCounter)
		d.kingdomWarPortal(w, s, e)
		if e.X < 1237 || e.X > 1239 || e.Y < 1966 || e.Y > 1968 || w.SentOfType(s, protocol.MsgMobCounter) != counters+1 {
			t.Errorf("war portal = %d,%d", e.X, e.Y)
		}
		d.rvr = kingdomWar{}
		d.kingdomWarPortal(w, s, e)
		if e.X < 1164 || e.X > 1166 || e.Y < 1720 || e.Y > 1722 {
			t.Errorf("peace portal = %d,%d", e.X, e.Y)
		}
	})
}

// TestKingdomWarBlocksTeleportCommands: a running war refuses the city commands;
// peacetime and the other commands are left alone.
func TestKingdomWarBlocksTeleportCommands(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(481))
	c := enterWorld(t, addr)
	defer c.Close()

	runInLoop(t, w, func() {
		s, _ := w.SessionByName("Hero")
		for _, state := range []uint8{1, 2} {
			d.rvr = kingdomWar{state: state}
			if !d.warBlocksTeleport(w, s, "armia") {
				t.Errorf("state %d let /armia through", state)
			}
			if d.warBlocksTeleport(w, s, "arch") {
				t.Errorf("state %d blocked /arch", state)
			}
		}
		d.rvr = kingdomWar{}
		if d.warBlocksTeleport(w, s, "armia") {
			t.Error("peacetime blocked /armia")
		}
	})
}
