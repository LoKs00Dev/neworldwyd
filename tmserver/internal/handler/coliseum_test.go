package handler

import (
	"os"
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Only the blocks 5-7 drop checks the kill spot's height; waves 0-2 always put
// the dust in the killer's bag (MobKilled.cpp, GenerateID 0-2 vs 5-7).
func TestColiseumDropHeightLock(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()

	runInLoop(t, w, func() {
		s, e := w.SessionByName("Hero")
		d.heights = &content.Grid{Dim: 1, Data: []byte{40}} // a wall at 0,0
		for gen, want := range map[int16]bool{0: true, 5: false} {
			dropped := false
			for range 200 {
				e.Carry[0] = world.Item{}
				d.generatorKill(w, s, e, &world.Entity{GenIndex: gen})
				dropped = dropped || e.Carry[0].Index != 0
			}
			if dropped != want {
				t.Errorf("block %d on a wall: dropped = %v, want %v", gen, dropped, want)
			}
		}
		d.heights = nil
	})
}

// The daily Coliseum (GuildProcess, Server.cpp:6941-7060): from 20:03 the doors
// lock and level 150-400 players are sent away, the waves spawn until 20:13, at
// 20:15 everything opens again and the leftover monsters are removed.
func TestColiseumSchedule(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()

	runInLoop(t, w, func() {
		s, e := w.SessionByName("Hero")
		for i := 1; i <= 19; i++ {
			w.SeedWorldItem(world.Item{Index: 471}, 2620, 1700, world.StateLocked)
		}
		w.GroundItem(13).State, w.GroundItem(14).State = world.StateOpen, world.StateOpen
		template, err := os.ReadFile("../../../Release/TMsrv/run/npc/Sobrevivente")
		if err != nil {
			t.Fatal(err)
		}
		mobID := w.SpawnMob(template, 2630, 1730)
		w.Entity(mobID).GenIndex = 1 // a Coliseum wave block

		at := func(hour, minute int) {
			d.now = func() time.Time { return time.Date(2026, 12, 1, hour, minute, 0, 0, time.UTC) }
			d.tickColiseum(w)
		}
		if d.coliseum.state != coliseumIdle {
			t.Fatalf("boot state %d, want %d (ColoState = 8)", d.coliseum.state, coliseumIdle)
		}
		at(19, 59)
		at(20, 5) // too late to reset: the legacy waits for the next day
		if d.coliseum.state != coliseumIdle {
			t.Fatalf("state %d: reset outside 20:00-20:02", d.coliseum.state)
		}

		at(20, 1)
		e.Level = 200
		w.SetEntityPos(s.Conn, 2620, 1720)
		for _, step := range []struct {
			minute int
			state  uint8
		}{{2, 0}, {3, 1}, {4, 2}, {5, 3}, {6, 3}, {7, 4}, {9, 5}, {11, 6}, {13, 7}} {
			at(20, step.minute)
			if d.coliseum.state != step.state {
				t.Fatalf("20:%02d: state %d, want %d", step.minute, d.coliseum.state, step.state)
			}
			switch step.minute {
			case 3:
				if w.GroundItem(13).State != world.StateLocked || w.GroundItem(14).State != world.StateLocked || !d.coliseum.levelCap {
					t.Error("20:03: doors 13-14 not locked or level cap off")
				}
				if e.X >= 2604 && e.X <= 2648 && e.Y >= 1708 && e.Y <= 1744 {
					t.Errorf("level 200 player left in the arena at %d,%d", e.X, e.Y)
				}
			case 5:
				if w.GroundItem(15).State != world.StateOpen || w.GroundItem(19).State != world.StateOpen {
					t.Error("20:05: inner doors 15-19 not open")
				}
			}
		}

		// Level cap: a level 150+ player walking into the arena is recalled.
		w.SetEntityPos(s.Conn, 2500, 1700)
		if !d.coliseumLevelGuard(w, s, e, 2620, 1720) {
			t.Error("level cap let a level 200 player in")
		}
		e.Level = 149
		if d.coliseumLevelGuard(w, s, e, 2620, 1720) {
			t.Error("level cap stopped a level 149 player")
		}

		at(20, 15)
		if d.coliseum.state != coliseumIdle || d.coliseum.levelCap {
			t.Errorf("20:15: state %d cap %v", d.coliseum.state, d.coliseum.levelCap)
		}
		if w.GroundItem(13).State != world.StateOpen || w.GroundItem(15).State != world.StateLocked {
			t.Error("20:15: doors not reset")
		}
		if w.Entity(mobID) != nil {
			t.Error("leftover Coliseum monster not removed")
		}
	})
}
