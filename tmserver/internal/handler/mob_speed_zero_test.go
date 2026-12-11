package handler

import (
	"io"
	"log/slog"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// A mob whose speed nibble is 0 never patrols or retreats, and its chase is one
// jump to the cell beside the target (CMob.cpp:894, 1017, 1198). Faces 219/220
// do not chase or patrol at all (CMob.cpp:1010, 1191).
func TestSpeedZeroMobMovement(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := New(Config{Log: log})
	w := world.New(world.Config{GridDim: 32}, log, nil, d.Handle)
	id := w.SpawnMobAt(world.MobSpawn{
		Template: aggressiveMob(), X: 5, Y: 5, GenIndex: -1,
		RouteType: 2, SegX: [5]int16{5, 0, 0, 0, 9}, SegY: [5]int16{5, 0, 0, 0, 5},
	})
	e := w.Entity(id)
	e.AttackRun = 0
	target := &world.Entity{ID: 1, X: 12, Y: 9}
	at := func(what string, x, y int16) {
		t.Helper()
		if e.X != x || e.Y != y {
			t.Fatalf("%s: pos = (%d,%d), want (%d,%d)", what, e.X, e.Y, x, y)
		}
	}

	for i := 0; i < 4; i++ {
		d.mobRoam(w, id, e)
	}
	at("roam", 5, 5)
	d.mobRetreat(w, id, e, &world.Entity{ID: 1, X: 6, Y: 6})
	at("retreat", 5, 5)
	d.mobStep(w, id, e, target)
	at("chase", 11, 8)

	e.Equip[0].Index = 219
	e.AttackRun = 3
	d.mobStep(w, id, e, &world.Entity{ID: 1, X: 20, Y: 20})
	at("face 219 chase", 11, 8)
	for i := 0; i < 4; i++ {
		d.mobRoam(w, id, e)
	}
	at("face 219 roam", 11, 8)
}
