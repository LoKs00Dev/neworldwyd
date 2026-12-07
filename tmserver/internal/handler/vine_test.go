package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestVineExpiresAndDiesForGood: a Muro de Espinhos mob (CreateMob type 3,
// Server.cpp:3249) leaves after its 30 s wait (legacy 40, user request) and never
// respawns when killed. It also never fights back (setBattle skips it).
func TestVineExpiresAndDiesForGood(t *testing.T) {
	d, w, _, _ := startOnePlayer(t)
	runInLoop(t, w, func() {
		d.vineMob = npcTemplate(t, "Vine")
		cast := func() *world.Entity {
			if !d.createVine(w, &protocol.MsgAttackBody{TargetX: 9, TargetY: 9}) {
				t.Fatal("vine not created")
			}
			var vine *world.Entity
			w.ForEachMob(func(_ int, m *world.Entity) { vine = m })
			return vine
		}
		vine := cast()
		if vine.NonCombatNPC {
			t.Error("vine is protected from damage")
		}
		attacker := w.Entity(w.SpawnMobAt(world.MobSpawn{Template: d.vineMob, X: 10, Y: 9, GenIndex: 5}))
		setBattle(w, vine.ID, vine, attacker)
		if vine.Target != 0 || hasEnemyList(vine) {
			t.Error("vine fights back")
		}
		w.DespawnMob(attacker.ID, 0)
		for range 31 {
			d.mobRoam(w, vine.ID, vine)
		}
		if w.Entity(vine.ID) == vine {
			t.Error("vine still there after its lifetime")
			w.DespawnMob(vine.ID, 0)
		}
		w.DespawnMob(cast().ID, 1)
		if ids := w.SpawnDueRespawns(^uint32(0)); len(ids) != 0 {
			t.Errorf("killed vine respawned: %v", ids)
		}
	})
}
