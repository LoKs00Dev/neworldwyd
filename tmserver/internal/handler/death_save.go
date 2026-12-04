package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/worldevents"
)

const itemResurrectScroll = 3463 // Pergaminho da Ressurreição

// deathSave runs the top of MobKilled (MobKilled.cpp:67-162) for a downed
// player: Nyerdes or the Resurrection Scroll. True means the death is cancelled,
// so the caller skips the kill message, the penalties and the kill rewards.
func (d *Dispatcher) deathSave(w *world.World, s *world.Session, e *world.Entity) bool {
	if fairy := &e.Equip[fairyEquipSlot]; fairy.Index == item769 {
		switch tower := d.events.tower.Phase(); {
		case d.rvr.state == 0 && tower == worldevents.TowerIdle && d.castleWar.state == 0:
			if level := refine.Level(*fairy); level > 0 {
				// Legacy quirk: only a literal EF_SANC pair is rewritten, with
				// the bare level (the pity counter is dropped).
				for i := range fairy.Effects {
					if fairy.Effects[i].Effect == efSanc {
						fairy.Effects[i].Value = uint8(level - 1)
						break
					}
				}
			} else {
				*fairy = world.Item{}
			}
			d.sendSlot(w, s, world.ItemPlaceEquip, fairyEquipSlot, *fairy)
			d.sendRefineMotion(w, s, e.ID, 14, 2)
			d.refreshEquip(w, s, e)
			d.revive(w, s, e)
			return true
		case d.rvr.state == 1 || tower == worldevents.TowerAnnounced || d.castleWar.state == 1:
			// Legacy war state 1: the death is cancelled but HP stays at 0.
			return true
		}
	}
	for i := range activeCarryLimit(e) {
		if e.Carry[i].Index != itemResurrectScroll {
			continue
		}
		consumeOneItem(&e.Carry[i])
		d.sendSlot(w, s, world.ItemPlaceCarry, i, e.Carry[i])
		e.MP = effectiveMaxMP(e)
		s.ReqMp = e.MP
		d.revive(w, s, e)
		return true
	}
	return false
}

// playerDowned resolves a player slain by another player, after the attack that
// did it was broadcast (MobKilled, _MSG_Attack.cpp:1750-1760). s is the killer's.
func (d *Dispatcher) playerDowned(w *world.World, s *world.Session, killer, victim *world.Entity) {
	vs := w.Session(victim.ID)
	if vs != nil && d.deathSave(w, vs, victim) {
		return
	}
	if d.castleAltarDeath(w, vs, victim) {
		return
	}
	if d.dueling(s.Conn, victim.ID) {
		// The duel-arena sweep (duel.go) handles the elimination: no PKPoint or
		// EXP, only the arena text (issue #427).
		if vs != nil {
			d.sendClientMessage(w, vs, inArenaNoExpLoss)
		}
		return
	}
	d.pvpKilled(w, killer, victim)
}

// revive refills HP and re-announces the player to itself and its viewers.
func (d *Dispatcher) revive(w *world.World, s *world.Session, e *world.Entity) {
	e.HP = effectiveMaxHP(e)
	s.ReqHp = e.HP
	d.sendScore(w, s, e)
	d.sendSetHpMp(w, s, e)
	d.broadcastPKState(w, s, e)
}
