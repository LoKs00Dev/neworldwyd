package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// The dust branches that bet the item itself (_MSG_UseItem.cpp:224-800). The
// fourth legacy branch, the arch stones 1752-1759 (:514), is not ported: every
// one of them carries EF_NOSANC, which refuses the refine before reaching it.
const (
	// celestialRollModulo/Fold: rand()%115, then `> 100` loses 15 (:276-279).
	celestialRollModulo = 115
	celestialRollFold   = 15
	// mobTypeCelestial is the EF_MOBTYPE of celestial/HC gear (:386).
	mobTypeCelestial = 3
	maxRefineLevel   = 15
	sealedMaxLevel   = 9

	earringSlot = 8
	earringPos  = 256 // g_pItemList[].nPos of an earring (:716)
	earringRate = 15  // rand()%100 <= 15
)

// celestialRate is g_pCelestialRate (Basedef.cpp:103), indexed by current level.
var celestialRate = [maxRefineLevel]int{100, 100, 100, 100, 100, 100, 100, 100, 70, 50, 40, 40, 40, 10, 5}

// isSealedGear reports the sealed items refined in the inventory (:187).
func isSealedGear(index int16) bool {
	switch {
	case index >= 1234 && index <= 1237, index >= 1369 && index <= 1372,
		index >= 1519 && index <= 1522, index >= 1669 && index <= 1672,
		index >= 1901 && index <= 1910, index == 1714:
		return true
	}
	return false
}

// refineSpecial handles a sealed, celestial or past-+9 earring target. It reports
// false when the target belongs to the standard path.
func (d *Dispatcher) refineSpecial(w *world.World, s *world.Session, e *world.Entity, t refineTarget, src, vol int) bool {
	dst := t.item
	level := refine.Level(*dst)
	switch {
	case t.place == world.ItemPlaceCarry && isSealedGear(dst.Index):
		d.refineGamble(w, s, e, t, src, level, sealedMaxLevel, func() { *dst = world.Item{} })
	case d.itemAbility(*dst, efMobType) == mobTypeCelestial:
		d.refineGamble(w, s, e, t, src, level, maxRefineLevel, func() { refine.Set(dst, 0, 0) })
	case vol == volDustLac && t.place == world.ItemPlaceEquip && t.slot == earringSlot &&
		level >= sealedMaxLevel && level < maxRefineLevel && d.itemPos[int(dst.Index)] == earringPos:
		won := w.Rand().Intn(refineRollModulo) <= earringRate
		d.settleGamble(w, s, e, t, src, level, won, func() { *dst = world.Item{} })
	default:
		return false
	}
	return true
}

// refineGamble is the roll shared by the sealed and celestial branches: refuse at
// the cap, plant the sanc pair, roll on g_pCelestialRate.
func (d *Dispatcher) refineGamble(w *world.World, s *world.Session, e *world.Entity, t refineTarget, src, level, maxLevel int, lose func()) {
	if level >= maxLevel || level == 0 && !refine.Bootstrap(t.item) {
		d.refineDustReject(w, s, e, src, refineMessageCantMore)
		return
	}
	roll := w.Rand().Intn(celestialRollModulo)
	if roll > 100 {
		roll -= celestialRollFold
	}
	d.settleGamble(w, s, e, t, src, level, roll <= celestialRate[level], lose)
}

// settleGamble applies the outcome: one level up, or the branch's penalty. The
// dust is spent either way.
func (d *Dispatcher) settleGamble(w *world.World, s *world.Session, e *world.Entity, t refineTarget, src, level int, won bool, lose func()) {
	if won {
		refine.Set(t.item, level+1, 0)
		d.sendRefineMessage(w, s, refineMessageSuccess)
	} else {
		lose()
		d.sendRefineMessage(w, s, refineMessageFailure)
	}
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, t.place, t.slot, *t.item)
	// The legacy only re-scores on success; a destroyed or reset equipped item
	// must drop its stats here too, since the derived score is cached.
	if t.place == world.ItemPlaceEquip {
		d.refreshEquip(w, s, e)
	}
	if won {
		d.sendRefineMotion(w, s, e.ID, refineMotionSuccess, refineMotionSuccessParm)
		return
	}
	d.sendRefineFailureMotion(w, s, e)
}
