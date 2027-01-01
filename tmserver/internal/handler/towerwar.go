package handler

import (
	"context"
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/worldevents"
)

const towerGenerator = 1078

var towerWarBox = areaBox{2445, 1850, 2546, 1920}

func (d *Dispatcher) tickTowerWar(w *world.World) {
	if d.tickCount%weatherTickPeriod != 0 {
		return
	}
	switch d.events.tower.Step(d.now(), d.expEvents.NewbieEvent) {
	case worldevents.TowerAnnounce:
		d.noticeAll(w, fmt.Sprintf(msgChannelWarBegin, 5)) // CWarTower.cpp:48-49
	case worldevents.TowerStart:
		d.clearTowerArea(w)
		d.spawnTower(w)
		d.noticeAll(w, msgBaseWarStart) // :60
	case worldevents.TowerEnd:
		// The legacy end only pays the owner 100 fame, with no notice (:65-105).
		d.clearTowerArea(w)
		if owner := d.events.towerOwner; owner != 0 {
			if info, ok := w.GuildInfo(owner); ok {
				if info.Fame > 2_000_000_000-100 {
					info.Fame = 2_000_000_000
				} else {
					info.Fame += 100
				}
				d.setGuildFame(w, owner, info.Fame)
			}
		}
	}
}

func (d *Dispatcher) clearTowerArea(w *world.World) {
	d.clearArea(w, towerWarBox)
	var ids []int
	w.ForEachMob(func(id int, e *world.Entity) {
		if e.GenIndex == towerGenerator {
			ids = append(ids, id)
		}
	})
	for _, id := range ids {
		w.DespawnMob(id, 3) // type 3 avoids the <=0 generator's 15s respawn queue
	}
}

func (d *Dispatcher) spawnTower(w *world.World) int {
	id := w.SpawnGeneratorLeader(towerGenerator)
	if id < 0 {
		d.log.Warn("tower war: generator leader spawn failed", "generator", towerGenerator)
		return -1
	}
	e := w.Entity(id)
	e.Guild, e.GuildLevel = d.events.towerOwner, 0
	e.MaxHP, e.HP = 10000, 10000
	d.revealSpawned(w, []int{id})
	return id
}

// towerKilled transfers the live tower to the killer's guild and immediately
// respawns it under that owner (CWarTower.cpp:272-309).
func (d *Dispatcher) towerKilled(w *world.World, reward, mob *world.Entity) bool {
	if mob.GenIndex != towerGenerator || d.events.tower.Phase() == worldevents.TowerIdle {
		return false
	}
	owner := reward.Guild
	if owner == 0 {
		return true
	}
	d.events.towerOwner = owner
	d.noticeAll(w, fmt.Sprintf(msgTowerDestroyed, reward.Name, d.guildDisplayName(w, owner))) // :126-127
	d.clearTowerArea(w)
	d.spawnTower(w)
	d.persistTowerOwner(w, owner)
	return true
}

func (d *Dispatcher) persistTowerOwner(w *world.World, owner uint16) {
	state := world.GuildTowerState{OwnerGuild: owner, UpdatedAtUnix: d.now().Unix()}
	d.towerState = state
	p := w.Persistence()
	if p == nil {
		return
	}
	w.GoDetached(func() func(*world.World) {
		if err := p.SaveGuildTowerState(context.Background(), state); err != nil {
			return func(*world.World) { d.log.Warn("tower owner persistence failed", "owner", owner, "err", err) }
		}
		return nil
	})
}

// Tower war SendNotice lines (Language.txt, Windows-1252).
const (
	msgBaseWarStart    = "Guerra entre Canais foi iniciada."                  // _DN_BASEWORSTART (425)
	msgChannelWarBegin = "A Guerra de Torres ser\xe1 iniciada em %d minutos." // _DN_CHANNELWAR_BEGIN (501)
	msgTowerDestroyed  = "O jogador %s da Guild %s destruiu a Torre."         // _SS_BASEWORKILLTOWER (536)
)

// CWarTower::TowerAttack (CWarTower.cpp:311-320).
func (d *Dispatcher) towerAttackAllowed(attacker, target *world.Entity) bool {
	if target.GenIndex != towerGenerator || d.events.tower.Phase() == worldevents.TowerIdle {
		return true
	}
	return attacker.Guild != 0 && attacker.Guild != target.Guild
}

func (d *Dispatcher) towerPvP(attacker, target *world.Entity) bool {
	return d.events.tower.Phase() == worldevents.TowerOpen &&
		towerWarBox.contains(attacker.X, attacker.Y) && towerWarBox.contains(target.X, target.Y)
}
