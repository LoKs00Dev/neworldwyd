package handler

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func startCartaServer(t *testing.T, withGens bool) (string, *Dispatcher, *world.World) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := New(Config{Log: log, ItemVolatiles: map[int]int{3171: volCartaDuelo, 3172: volCartaDuelo, 1731: volCartaDuelo, 446: volGuildBoard}})
	w := world.New(world.Config{GridDim: world.DefaultGridDim}, log, duelDB(), d.Handle)
	if withGens {
		gens := make([]*world.Generator, 2425)
		for _, base := range cartaGenBase {
			for off := 0; off < 10; off++ {
				room := min(off/2, 3)
				p := cartaPos[room]
				gens[base+off] = &world.Generator{
					MaxNumMob: 1, LeaderTmpl: expMobTemplate(50, 1000, 0),
					SegX: [5]int16{p[0] + 2}, SegY: [5]int16{p[1]},
				}
			}
		}
		w.RegisterGenerators(gens)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = w.Serve(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("carta server did not stop")
		}
	})
	return ln.Addr().String(), d, w
}

func TestCartaRoomOf(t *testing.T) {
	tests := []struct {
		gen, room, first, last int
	}{
		{2394, 0, 0, 0},
		{2395, 1, 2395, 2396},
		{2396, 1, 2395, 2396},
		{2397, 2, 2397, 2398},
		{2400, 3, 2399, 2400},
		{2401, 4, 2401, 2404},
		{2404, 4, 2401, 2404},
		{2405, 1, 2405, 2406},
		{2413, 4, 2411, 2414},
		{2415, 1, 2415, 2416},
		{2424, 4, 2421, 2424},
		{2425, 0, 0, 0},
	}
	for _, tc := range tests {
		room, first, last := cartaRoomOf(tc.gen)
		if room != tc.room || first != tc.first || last != tc.last {
			t.Errorf("cartaRoomOf(%d) = %d,%d,%d; want %d,%d,%d", tc.gen, room, first, last, tc.room, tc.first, tc.last)
		}
	}
}

func TestCartaKind(t *testing.T) {
	for idx, want := range map[int16]int{3171: 0, 3172: 1, 1731: 2} {
		if got := cartaKind(idx); got != want {
			t.Errorf("cartaKind(%d) = %d, want %d", idx, got, want)
		}
	}
}

func TestCartaRefusals(t *testing.T) {
	tests := []struct {
		name     string
		withGens bool
		setup    func(w *world.World)
	}{
		{"away from altar", true, func(w *world.World) { w.SetEntityPos(1, 1000, 1000) }},
		{"party member", true, func(w *world.World) { w.Entity(1).Leader = 2 }},
		{"run in progress", true, func(w *world.World) { w.SetEntityPos(2, 800, 3650) }},
		{"missing generators", false, func(*world.World) {}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			addr, d, w := startCartaServer(t, tc.withGens)
			a := enterWorldAs(t, addr, "tester")
			defer a.Close()
			b := enterWorldAs(t, addr, "tradeb")
			defer b.Close()
			drainWaterClient(a)
			drainWaterClient(b)
			runInLoop(t, w, func() {
				e := w.Entity(1)
				w.SetEntityPos(1, 1044, 1688)
				w.SetEntityPos(2, 100, 100)
				e.Carry[0] = world.Item{Index: 3171}
				tc.setup(w)
				d.useCartaDuelo(w, w.Session(1), e, 0)
				if e.Carry[0].Index != 3171 {
					t.Error("card consumed on refusal")
				}
				if d.carta != (cartaState{}) {
					t.Errorf("run started: %+v", d.carta)
				}
			})
		})
	}
}

// Every six seconds each room's players read its live mobs, summed over the
// three cards' generators (ProcessSecMinTimer.cpp:518-533).
func TestCartaMobCounter(t *testing.T) {
	addr, d, w := startCartaServer(t, true)
	a := enterWorldAs(t, addr, "tester")
	defer a.Close()
	b := enterWorldAs(t, addr, "tradeb")
	defer b.Close()
	drainWaterClient(a)
	drainWaterClient(b)
	runInLoop(t, w, func() {
		w.SetEntityPos(1, 800, 3600) // room 4
		w.SetEntityPos(2, 100, 100)
		w.GenerateMob(2401)
		w.GenerateMob(2424)
		in, out := w.SentOfType(w.Session(1), protocol.MsgMobLeft), w.SentOfType(w.Session(2), protocol.MsgMobLeft)
		d.tickCount = runeQuestCoelhoPeriod
		d.tickCarta(w)
		if w.SentOfType(w.Session(1), protocol.MsgMobLeft) != in+1 || w.SentOfType(w.Session(2), protocol.MsgMobLeft) != out {
			t.Error("counter not sent to exactly the players in a room")
		}
		if got := cartaRoomMobs(w, 4); got != 2 {
			t.Errorf("room 4 mobs = %d, want 2", got)
		}
		d.tickCount++
		d.tickCarta(w)
		if w.SentOfType(w.Session(1), protocol.MsgMobLeft) != in+1 {
			t.Error("counter sent off the six-second beat")
		}
	})
}

func TestCartaFullRun(t *testing.T) {
	addr, d, w := startCartaServer(t, true)
	a := enterWorldAs(t, addr, "tester")
	defer a.Close()
	b := enterWorldAs(t, addr, "tradeb")
	defer b.Close()
	drainWaterClient(a)
	drainWaterClient(b)
	runInLoop(t, w, func() {
		leader, member := w.Entity(1), w.Entity(2)
		leader.PartyList[0] = 2
		member.Leader = 1
		w.SetEntityPos(1, 1044, 1688)
		w.SetEntityPos(2, 100, 100)
		leader.Carry[0] = world.Item{Index: 3172} // N: generators 2395..2404
		d.useCartaDuelo(w, w.Session(1), leader, 0)
		if leader.Carry[0].Index != 0 {
			t.Error("card not consumed")
		}
		if d.carta != (cartaState{time: cartaRoomTime, room: 1}) {
			t.Fatalf("state after use: %+v", d.carta)
		}
		for _, p := range []*world.Entity{leader, member} {
			if p.X != cartaPos[0][0] || p.Y != cartaPos[0][1] {
				t.Errorf("entity %d at %d,%d; want room 1", p.ID, p.X, p.Y)
			}
		}
		mobsOf := func(first, last int) []*world.Entity {
			var out []*world.Entity
			w.ForEachMob(func(_ int, m *world.Entity) {
				if g := int(m.GenIndex); g >= first && g <= last {
					out = append(out, m)
				}
			})
			return out
		}
		if n := len(mobsOf(2395, 2404)); n != 9 {
			t.Errorf("spawned %d mobs, want 9 (8 room gens + first boss)", n)
		}
		killAll := func(mobs []*world.Entity) {
			for _, m := range mobs {
				d.cartaMobKilled(w, m)
				w.DespawnMob(m.ID, 1)
			}
		}

		// Room 1 cleared by kills: party moves to room 2.
		killAll(mobsOf(2395, 2396))
		if d.carta.room != 2 || leader.X != cartaPos[1][0] || leader.Y != cartaPos[1][1] {
			t.Fatalf("after room 1: %+v at %d,%d", d.carta, leader.X, leader.Y)
		}

		// Room 2 runs out of time: party moves to room 3 anyway, dead raised.
		member.HP = 0
		d.carta.time = 2
		d.tickCount += 4 - d.tickCount%4
		d.tickCarta(w)
		if d.carta != (cartaState{time: cartaRoomTime, room: 3}) {
			t.Fatalf("after room 2 timeout: %+v", d.carta)
		}
		if member.X != cartaPos[2][0] || member.Y != cartaPos[2][1] || member.HP != 1 {
			t.Errorf("member at %d,%d hp %d", member.X, member.Y, member.HP)
		}

		// Ticks off the four-second beat do nothing.
		d.tickCount++
		d.tickCarta(w)
		if d.carta.time != cartaRoomTime {
			t.Error("tick off the beat counted")
		}

		killAll(mobsOf(2399, 2400))
		if d.carta.room != 4 || leader.X != cartaPos[3][0] {
			t.Fatalf("after room 3: %+v at %d,%d", d.carta, leader.X, leader.Y)
		}
		killAll(mobsOf(2401, 2404))
		if d.carta != (cartaState{time: cartaEndTime, room: 4}) {
			t.Fatalf("after boss: %+v", d.carta)
		}
		for range cartaEndTime {
			d.tickCount += 4 - d.tickCount%4
			d.tickCarta(w)
		}
		if d.carta != (cartaState{}) {
			t.Errorf("run not ended: %+v", d.carta)
		}
		if cartaQuestArea.contains(leader.X, leader.Y) || cartaQuestArea.contains(member.X, member.Y) {
			t.Error("party still inside the secret room")
		}
	})
}
