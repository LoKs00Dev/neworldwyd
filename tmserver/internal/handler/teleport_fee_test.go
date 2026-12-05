package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Every destination command charges teleportFee; without the gold the player
// stays put and pays nothing. A command with no destination is free.
func TestTeleportCommandFee(t *testing.T) {
	d, w, _, run := pvpKilledFixture(t, 2185, 2100)
	type result struct {
		coin  int32
		moved bool
	}
	got := map[string]result{}
	run(func(s, _ *world.Session, e, _ *world.Entity) {
		try := func(name, cmd string, coin int32) {
			e.Coin = coin
			x, y := e.X, e.Y
			d.runCommand(w, s, cmd, nil)
			got[name] = result{e.Coin, e.X != x || e.Y != y}
		}
		try("poor", "armia", teleportFee-1)
		try("neutral king", "rei", teleportFee)
		for _, cmd := range []string{"armia", "kefra", "reino"} {
			try(cmd, cmd, teleportFee+5)
		}
	})
	want := map[string]result{
		"poor": {teleportFee - 1, false}, "neutral king": {teleportFee, false},
		"armia": {5, true}, "kefra": {5, true}, "reino": {5, true},
	}
	for name, exp := range want {
		if got[name] != exp {
			t.Errorf("%s: %+v, want %+v", name, got[name], exp)
		}
	}
}
