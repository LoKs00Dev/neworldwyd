package handler

import (
	"slices"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// The Coliseum waves pay an extra dust/stone roll (MobKilled.cpp:1806-1848).
func TestColiseumKillDrops(t *testing.T) {
	for gen, want := range map[int16][]int16{
		0: {419, 420}, 2: {419, 420},
		5: {419, 421, 422, 423, 424, 425, 426, 427}, 7: {419, 421, 422, 423, 424, 425, 426, 427},
		4: nil, -1: nil,
	} {
		d, w, killer := mobKilledWorld(t)
		got := map[int16]bool{}
		for range 400 {
			id := w.SpawnMobAt(world.MobSpawn{Template: expMobTemplate(1, 0, 0), X: 6, Y: 5, GenIndex: gen})
			d.mobKilled(w, killer, w.Entity(id))
			for i := range killer.Carry {
				if it := killer.Carry[i]; !it.Empty() {
					got[it.Index] = true
					killer.Carry[i] = world.Item{}
				}
			}
		}
		if (len(got) > 0) != (want != nil) {
			t.Errorf("gen %d: drops %v, want from %v", gen, got, want)
		}
		for index := range got {
			if !slices.Contains(want, index) {
				t.Errorf("gen %d: unexpected drop %d", gen, index)
			}
		}
	}
}

// Killing the Orc_Guerreiro (generator 3) recalls the killer (MobKilled.cpp:1787).
func TestOrcWarriorKillRecalls(t *testing.T) {
	d, w, _, run := pvpKilledFixture(t, 2185, 2100)
	var moved bool
	run(func(_, _ *world.Session, killer, _ *world.Entity) {
		x, y := killer.X, killer.Y
		id := w.SpawnMobAt(world.MobSpawn{Template: expMobTemplate(1, 0, 0), X: x + 2, Y: y, GenIndex: orcWarriorGen})
		d.mobKilled(w, killer, w.Entity(id))
		moved = killer.X != x || killer.Y != y
	})
	if !moved {
		t.Error("killer was not recalled")
	}
}

// A dying player wearing the Imp or the Griupan spends one refine level of it
// (MobKilled.cpp:3483-3503).
func TestDeathWearsAttackFairy(t *testing.T) {
	downs := map[string]func(d *Dispatcher, w *world.World, ks *world.Session, killer, victim *world.Entity){
		"mob": func(d *Dispatcher, w *world.World, _ *world.Session, killer, victim *world.Entity) {
			d.mobHitPlayerAfter(w, killer.ID, killer, victim)
		},
		"player": func(d *Dispatcher, w *world.World, ks *world.Session, killer, victim *world.Entity) {
			d.playerDowned(w, ks, killer, victim)
		},
	}
	for name, down := range downs {
		for _, fairy := range []int16{itemImp, item1726} {
			d, w, _, run := pvpKilledFixture(t, 2185, 2100)
			var after, gone world.Item
			run(func(ks, _ *world.Session, killer, victim *world.Entity) {
				victim.Equip[fairyEquipSlot] = refined(fairy, 1)
				victim.HP = 0
				down(d, w, ks, killer, victim)
				after = victim.Equip[fairyEquipSlot]
				victim.HP = 0
				down(d, w, ks, killer, victim)
				gone = victim.Equip[fairyEquipSlot]
			})
			if after.Index != fairy || refine.Level(after) != 0 || !gone.Empty() {
				t.Errorf("%s/%d: after = %+v, gone = %+v", name, fairy, after, gone)
			}
		}
	}
}
