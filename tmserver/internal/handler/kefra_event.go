package handler

import (
	"context"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

const kefraIOTimeout = 5 * time.Second

type kefraRuntime struct {
	busy          bool
	savedRevision int64
	retryAt       time.Time
}

// nextKefraSpawn uses calendar arithmetic so a DST change cannot move noon.
func nextKefraSpawn(now time.Time) time.Time {
	now = now.In(time.Local)
	days := (int(time.Tuesday) - int(now.Weekday()) + 7) % 7
	next := time.Date(now.Year(), now.Month(), now.Day()+days, 12, 0, 0, 0, time.Local)
	if !next.After(now) {
		next = next.AddDate(0, 0, 7)
	}
	return next
}

func (d *Dispatcher) tickKefra(w *world.World) {
	now := d.now()
	st, loaded := w.KefraState()
	if !loaded {
		d.loadKefra(w, now)
		return
	}
	st = d.advanceKefraSchedule(w, st, now)
	if !st.Defeated {
		d.spawnKefraMobs(w)
	}
	d.saveKefra(w, now)
}

func (d *Dispatcher) advanceKefraSchedule(w *world.World, st world.KefraState, now time.Time) world.KefraState {
	if now.Unix() >= st.NextSpawnUnix {
		// Only an online loop crosses this boundary. Loading a saved cycle
		// skips missed occurrences without closing an already-open city.
		st.LastSpawnUnix = st.NextSpawnUnix
		st.NextSpawnUnix = nextKefraSpawn(now).Unix()
		st.Defeated, st.DefeatNotice = false, ""
		st.Revision++
		w.SetKefraState(st)
		d.expEvents.KefraLive = false
	}
	return st
}

func (d *Dispatcher) loadKefra(w *world.World, now time.Time) {
	if d.kefra.busy || now.Before(d.kefra.retryAt) {
		return
	}
	p := w.Persistence()
	if p == nil {
		d.applyKefraState(w, world.KefraState{})
		return
	}
	d.kefra.busy = true
	w.GoDetached(func() func(*world.World) {
		ctx, cancel := context.WithTimeout(context.Background(), kefraIOTimeout)
		defer cancel()
		st, err := p.LoadKefraState(ctx)
		return func(w *world.World) {
			d.kefra.busy = false
			if err != nil {
				d.kefra.retryAt = d.now().Add(kefraIOTimeout)
				d.log.Error("load kefra state failed; event unavailable", "err", err)
				return
			}
			d.applyKefraState(w, st)
		}
	})
}

func (d *Dispatcher) applyKefraState(w *world.World, st world.KefraState) {
	now := d.now()
	d.kefra.savedRevision = st.Revision
	if st.Revision == 0 {
		st = world.KefraState{Defeated: d.expEvents.KefraLive, NextSpawnUnix: nextKefraSpawn(now).Unix(), Revision: 1}
	} else if st.NextSpawnUnix <= now.Unix() {
		st.NextSpawnUnix = nextKefraSpawn(now).Unix()
		st.Revision++
	}
	w.SetKefraState(st)
	d.expEvents.KefraLive = st.Defeated // legacy name means defeated, not alive
	if !st.Defeated {
		d.spawnKefraMobs(w)
	}
	d.saveKefra(w, now)
}

func (d *Dispatcher) saveKefra(w *world.World, now time.Time) {
	st, loaded := w.KefraState()
	if !loaded || d.kefra.busy || st.Revision <= d.kefra.savedRevision || now.Before(d.kefra.retryAt) {
		return
	}
	p := w.Persistence()
	if p == nil {
		d.kefra.savedRevision = st.Revision
		return
	}
	d.kefra.busy = true
	// Capture a value snapshot; only the callback touches the loop-owned state.
	w.GoDetached(func() func(*world.World) {
		ctx, cancel := context.WithTimeout(context.Background(), kefraIOTimeout)
		defer cancel()
		err := p.SaveKefraState(ctx, st)
		return func(w *world.World) {
			d.kefra.busy = false
			if err != nil {
				d.kefra.retryAt = d.now().Add(kefraIOTimeout)
				d.log.Error("save kefra state failed; will retry", "revision", st.Revision, "err", err)
				return
			}
			d.kefra.savedRevision = st.Revision
			d.saveKefra(w, d.now())
		}
	})
}

func (d *Dispatcher) spawnKefraMobs(w *world.World) {
	for idx := world.KefraBossGenIndex; idx <= world.KefraGuardLast; idx++ {
		g := w.GeneratorAt(idx)
		if !world.IsKefraGenerator(idx) || g == nil || g.CurrentNumMob != 0 {
			continue
		}
		// A failed placement remains pending; retrying cannot duplicate a boss
		// or a group that already spawned on an earlier tick.
		ids := w.GenerateMob(idx)
		for _, id := range ids {
			if m := w.Entity(id); m != nil {
				m.NonCombatNPC = false // boss and its mages are always fightable
			}
		}
		d.revealSpawned(w, ids)
	}
}

func (d *Dispatcher) kefraMobKilled(w *world.World, mob, killer *world.Entity) {
	if !world.IsKefraGenerator(int(mob.GenIndex)) || mob.Summoner != 0 {
		return
	}
	st, loaded := w.KefraState()
	if !loaded || st.Defeated {
		return
	}
	// A death packet can arrive just after noon but before the timer. Consume
	// that occurrence while the boss was still alive, so it cannot respawn
	// again on the very next tick.
	st = d.advanceKefraSchedule(w, st, d.now())
	if int(mob.GenIndex) == world.KefraBossGenIndex {
		st.Defeated = true
		st.Revision++
		st.DefeatNotice = d.announceKefraDefeat(w, killer)
		d.kefraBossLoot(w, mob, killer)
		w.SetKefraState(st)
		d.expEvents.KefraLive = true
		d.saveKefra(w, d.now())
		d.clearKefraOnClients(w)
		return
	}
	// MobKilled.cpp:2989 immediately replenishes these generators while alive.
	d.revealSpawned(w, w.GenerateMob(int(mob.GenIndex)))
}

// kefraBossLoot ports MobKilled.cpp:1494-1509: for every mob standing in the
// hall (x 2335-2394, y 3896-3954) the boss hands one random Carry[0..59] item
// to the last hitter through PutItem. The shipped Kefra template has an empty
// Carry, so nothing drops until loot is added to it.
func (d *Dispatcher) kefraBossLoot(w *world.World, boss, killer *world.Entity) {
	if killer != nil && !world.IsPlayer(killer.ID) {
		killer = w.Entity(killer.Summoner)
	}
	if killer == nil || !world.IsPlayer(killer.ID) {
		return
	}
	for x := int16(2335); x < 2395; x++ {
		for y := int16(3896); y < 3955; y++ {
			if id, ok := w.EntityAt(x, y); !ok || world.IsPlayer(id) {
				continue
			}
			if it := boss.Carry[w.Rand().Intn(60)]; it.Index != 0 {
				d.putMobDrop(w, killer, it)
			}
		}
	}
}

// Guarda_Kefra hall (the boss room box of kefraBossLoot). Local addition, not in
// the legacy: guards chase anyone who hits the boss or a guard, anywhere in the hall.
const kefraGuardLeash = 8 // tiles past the hall edge before a guard drops the chase

func inKefraHall(x, y, margin int16) bool {
	return x >= 2335-margin && x <= 2394+margin && y >= 3896-margin && y <= 3954+margin
}

func isKefraGuard(e *world.Entity) bool {
	return e != nil && int(e.GenIndex) >= world.KefraGuardFirst && int(e.GenIndex) <= world.KefraGuardLast
}

// kefraRally sends every living guard after a player who struck the boss or a guard.
func (d *Dispatcher) kefraRally(w *world.World, attacker, struck *world.Entity) {
	if !world.IsPlayer(attacker.ID) || !isKefraBoss(struck) && !isKefraGuard(struck) {
		return
	}
	w.ForEachMob(func(id int, m *world.Entity) {
		if isKefraGuard(m) && m.HP > 0 && m.Target == 0 {
			setBattle(w, id, m, attacker)
		}
	})
}

// kefraGuardDustPct is the chance, per kill, of each dust (Ori and Lac rolled
// separately) from a Guarda_Kefra. Local addition, not in the legacy.
const kefraGuardDustPct = 10

func (d *Dispatcher) kefraGuardDust(w *world.World, reward *world.Entity) {
	for _, item := range []int16{itemOriDust, itemLacDust} {
		if w.Rand().Intn(100) >= kefraGuardDustPct {
			continue
		}
		it := world.Item{Index: item}
		refine.ItemBonus(&it, 0, false, 0, d.bonusItem(item), w.Rand().Rand)
		d.putMobDrop(w, reward, it)
	}
}

// kefraDeadPanel makes every client forget the boss: TMScene.cpp:1510-1518 kills the
// remembered Kefra model and zeroes m_dwKhepraID, without which the client shows no
// confirmation box at the Deserto -> Kefra portal (TMFieldScene.cpp:8013) and keeps its
// portal effect hidden until the player relogs. Local addition, not in the legacy server.
const kefraDeadPanel = " !!#E"

func (d *Dispatcher) clearKefraOnClients(w *world.World) {
	w.ForEachPlaying(-1, func(s *world.Session, _ *world.Entity) {
		d.sendClientMessage(w, s, kefraDeadPanel)
	})
}
