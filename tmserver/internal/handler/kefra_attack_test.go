package handler

import (
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"sync/atomic"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestKefraBossTakesDamage attacks the real npc/Kefra template as generator 396
// and checks the player's hit lands on it (HP drops, Dam entry non-zero).
func TestKefraBossTakesDamage(t *testing.T) {
	tmpl, err := os.ReadFile("../../../Release/TMsrv/run/npc/Kefra")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	clock := &atomic.Uint32{}
	clock.Store(serverTime)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := New(Config{Log: log})
	w := world.New(world.Config{GridDim: 64, Now: clock.Load}, log, combatDB(), d.Handle)
	gens := make([]*world.Generator, 401)
	gens[396] = &world.Generator{MinuteGenerate: -1, MaxNumMob: 1, SegX: [5]int16{6}, SegY: [5]int16{5}, LeaderTmpl: tmpl}
	w.RegisterGenerators(gens)
	ids := w.GenerateMob(396)
	if len(ids) != 1 {
		t.Fatalf("generated %d", len(ids))
	}
	e := w.Entity(ids[0])
	startHP := e.HP
	t.Logf("kefra: id=%d hp=%d/%d clan=%d noncombat=%v ac=%d", ids[0], e.HP, e.MaxHP, e.Clan, e.NonCombatNPC, e.AC)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = w.Serve(ctx, ln); close(done) }()
	defer func() { cancel(); <-done }()

	c := enterWorld(t, ln.Addr().String())
	defer c.Close()
	attackFrame(t, c, serverTime, ids[0], 0)
	for i := 0; i < 20; i++ {
		ty, payload, ok := readMaybe(t, c)
		if !ok {
			break
		}
		if ty != protocol.MsgAttack {
			continue
		}
		var got protocol.MsgAttackBody
		if err := got.Decode(payload); err != nil {
			t.Fatal(err)
		}
		t.Logf("attack echo: %+v hp=%d", got.Dam, w.Entity(ids[0]).HP)
		if hp := w.Entity(ids[0]).HP; hp != startHP {
			t.Fatalf("hp=%d, want %d: fairy 1937 must divide hit by 2000", hp, startHP)
		}
		if len(got.Dam) == 0 || got.Dam[0].Damage <= 0 {
			t.Fatalf("no damage on Kefra: %+v", got.Dam)
		}
		return
	}
	t.Fatal("no MsgAttack echo for Kefra hit")
}
