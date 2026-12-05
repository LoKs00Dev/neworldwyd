package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// startTwoPlayers is startOnePlayer with a second connection, for loop-side
// tests that need both sides of a guild battle.
func startTwoPlayers(t *testing.T) (*Dispatcher, *world.World, [2]*world.Session, [2]*world.Entity) {
	t.Helper()
	addr, d, w, _ := startKefraServer(t, duelDB())
	a := enterWorldAs(t, addr, "tester")
	t.Cleanup(func() { _ = a.Close() })
	b := enterWorldAs(t, addr, "tradeb")
	t.Cleanup(func() { _ = b.Close() })
	var s [2]*world.Session
	var e [2]*world.Entity
	runInLoop(t, w, func() {
		s[0], e[0] = w.SessionByName("Hero")
		s[1], e[1] = w.SessionByName("HeroB")
	})
	return d, w, s, e
}

// guildBattle runs the invite (A asks B) and the accept of a guild battle.
func guildBattle(d *Dispatcher, w *world.World, s [2]*world.Session, duelType int32) {
	d.reqRanking(w, s[0], protocol.Header{}, protocol.EncodeStandardParm2(int32(s[1].Conn), duelType))
	d.reqRanking(w, s[1], protocol.Header{}, protocol.EncodeStandardParm2(int32(s[0].Conn), 4))
}

func TestGuildBattleNeedsRanks(t *testing.T) {
	d, w, s, e := startTwoPlayers(t)
	runInLoop(t, w, func() {
		e[0].Guild, e[1].Guild = 1, 2
		e[0].GuildLevel = guildLeaderLevel // the target has no rank
		guildBattle(d, w, s, 1)
		if d.duel.active || s[0].DuelTarget != 0 {
			t.Fatalf("5v5 invite without ranks on both sides: active=%v target=%d", d.duel.active, s[0].DuelTarget)
		}
	})
}

func TestGuildBattleFromWaitingArea(t *testing.T) {
	d, w, s, e := startTwoPlayers(t)
	runInLoop(t, w, func() {
		for i := range e {
			e[i].Guild, e[i].GuildLevel, e[i].HP = uint16(i+1), guildLeaderLevel, 50
			w.SetEntityPos(s[i].Conn, int16(2570+i), 1700)
		}
		guildBattle(d, w, s, 1)
		if !d.duel.active || d.duel.ticksLeft != guildDuelTicks {
			t.Fatalf("battle: active=%v ticks=%d", d.duel.active, d.duel.ticksLeft)
		}
		// DoRanking's conn is the accepter: its guild takes the first spawn.
		if e[1].X != duelSpawn1X || e[1].Y != duelSpawn1Y {
			t.Errorf("accepter guild at %d,%d", e[1].X, e[1].Y)
		}
		if e[0].X != duelSpawn2X || e[0].Y != duelSpawn2Y {
			t.Errorf("requester guild at %d,%d", e[0].X, e[0].Y)
		}
		if !d.dueling(w, s[0].Conn, s[1].Conn) {
			t.Error("members of the two guilds inside the arena must be able to fight")
		}
		e[0].HP = 0
		for range duelCheckEvery * duelStepTicks {
			d.sweepDuelArena(w)
		}
		if d.duel.active {
			t.Fatal("battle still active with one guild wiped out")
		}
		if e[1].X != duelExitX || e[1].Y != duelExitY {
			t.Errorf("survivor at %d,%d, want the exit", e[1].X, e[1].Y)
		}
	})
}

func TestGuildBattleHundredSummonsFromNippleheim(t *testing.T) {
	d, w, s, e := startTwoPlayers(t)
	runInLoop(t, w, func() {
		e[0].Guild, e[1].Guild = 1, 2
		w.SetEntityPos(s[0].Conn, 3650, 3120) // Nippleheim, village 3
		w.SetEntityPos(s[1].Conn, 2090, 2090) // Armia: not summoned
		guildBattle(d, w, s, 3)
		if !d.duel.active {
			t.Fatal("100v100 battle did not start")
		}
		if e[0].X < duelBoxX1 || e[0].X > duelBoxX2 || e[0].Y < duelBoxY1 || e[0].Y > duelBoxY2 {
			t.Errorf("Nippleheim member not summoned: %d,%d", e[0].X, e[0].Y)
		}
		if e[1].X != 2090 || e[1].Y != 2090 {
			t.Errorf("member outside village 3 moved to %d,%d", e[1].X, e[1].Y)
		}
	})
}
