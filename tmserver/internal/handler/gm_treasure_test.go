package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestGMTreasureAndCreate covers +trsource/+trtarget/+trrate with the GOLD_DRAGON
// exchange, and +create from the boss templates.
func TestGMTreasureAndCreate(t *testing.T) {
	d, w, s, e := startOnePlayer(t)
	runInLoop(t, w, func() {
		d.cfg.BossMobs = map[string][]byte{"boss": npcTemplate(t, "Shaman")}
		for _, line := range []string{"trsource 1 413", "trtarget 1 1 412 61 5", "trrate 1 1 1000", "create Boss", "saveall"} {
			d.runLegacyGM(w, s, line)
		}
		e.Carry[0] = world.Item{Index: 413}
		if !d.goldDragonTreasure(w, s, e, e) {
			t.Fatal("exchange did not match the source item")
		}
		want := world.Item{Index: 412}
		want.Effects[0] = world.Effect{Effect: 61, Value: 5}
		if e.Carry[0] != want {
			t.Errorf("carry[0] = %+v, want %+v", e.Carry[0], want)
		}
		var boss *world.Entity
		w.ForEachMob(func(_ int, m *world.Entity) {
			if m.NoRespawn {
				boss = m
			}
		})
		if boss == nil {
			t.Error("create: no one-shot mob spawned")
		}
	})
}
