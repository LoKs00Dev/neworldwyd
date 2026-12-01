package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Barras de Mithril (_MSG_UseItem.cpp:4383-4987): EF_VOLATILE 235..238
// (items 3027..3030) raise one stat effect of a +10 (or higher) EF_MOBTYPE 1
// equipment piece. All four share the roll and the outcome tail; what differs is
// the stat, its step and cap, the slots allowed and the success rate.
const (
	volMytrilDamage   = 235
	volMytrilMagic    = 236
	volMytrilDefense  = 237
	volMytrilCritical = 238

	mytrilMinSanc = 10 // REF_10

	efACAdd2 = 72 // EF_ACADD2 (ItemEffect.h)

	mytrilMotionFail      = 15 // SendEmotion(conn, 15, 0) when Equip[0]/10 != 0
	mytrilMotionFailRobe  = 20 // SendEmotion(conn, 20, 0) otherwise
	mytrilDowngradeOdds   = 7  // a failed roll downgrades on rand()%7 == 0
	mytrilRollRange       = 115
	mytrilRollFold        = 100 // _rand > 100 → _rand -= 15
	mytrilRollFoldAmount  = 15
	mytrilRateDefense     = 50
	mytrilRateOther       = 18
	mytrilWeaponSlotRight = 6
	mytrilWeaponSlotLeft  = 7
)

const (
	msgNeedRefine10   = "O item deve ter no m\xednimo a refina\xe7\xe3o +10." // _NN_10 (553)
	msgCantUpgradeThe = "N\xe3o \xe9 poss\xedvel aprimorar este item."        // hard-coded in the four blocks
)

// mytrilRule is one bar's stat logic. check reports whether the bar may be
// used on dest (and whether to say why); up and down apply the success and the
// downgrade to the first matching effect.
type mytrilRule struct {
	rate     int
	weapons  bool // whether Equip[6]/[7] are accepted (the Defesa bar refuses them)
	check    func(d *Dispatcher, dest *world.Item, weapon bool) (ok, say bool)
	up, down func(dest *world.Item, weapon bool, slot int)
}

func isMytrilVol(vol int) bool { return vol >= volMytrilDamage && vol <= volMytrilCritical }

// pick returns a when the bar goes on a weapon slot, b otherwise — the
// legacy's "DestPos != 6 && DestPos != 7 ? b : a".
func pick(weapon bool, a, b int) int {
	if weapon {
		return a
	}
	return b
}

// firstEffect returns the first of dest's three effects whose id is a or b.
func firstEffect(dest *world.Item, a, b uint8) *world.Effect {
	for i := range dest.Effects {
		if ef := &dest.Effects[i]; ef.Effect == a || ef.Effect == b {
			return ef
		}
	}
	return nil
}

// nosancDamage is BASE_GetItemAbilityNosanc(dest, EF_DAMAGE): a nPos 32 item
// with EF_DAMAGE2 in slot 1 or 2 reads EF_DAMAGE2 instead (Basedef.cpp).
func (d *Dispatcher) nosancDamage(dest world.Item) int {
	if d.itemPos[int(dest.Index)] == 32 && (dest.Effects[1].Effect == efDamage2 || dest.Effects[2].Effect == efDamage2) {
		return d.itemAbility(dest, efDamage2)
	}
	return d.itemAbility(dest, efDamage)
}

// inRange is the shared "dam < min_add || dam >= max_add → refuse" gate.
func mytrilInRange(v, lo, hi int) bool { return v >= lo && v < hi }

var mytrilRules = map[int]mytrilRule{
	volMytrilDamage: {
		rate: mytrilRateOther, weapons: true,
		check: func(d *Dispatcher, dest *world.Item, weapon bool) (bool, bool) {
			return mytrilInRange(d.nosancDamage(*dest), pick(weapon, 45, 12), pick(weapon, 81, 42)), false
		},
		up: func(dest *world.Item, weapon bool, _ int) {
			if ef := firstEffect(dest, efDamage, efDamage2); ef != nil {
				ef.Effect = efDamage
				ef.Value = uint8(min(int(ef.Value)+pick(weapon, 9, 6), pick(weapon, 81, 42)))
			}
		},
		down: func(dest *world.Item, weapon bool, _ int) {
			if ef := firstEffect(dest, efDamage, efDamage2); ef != nil {
				ef.Effect = efDamage
				if step := pick(weapon, 9, 6); int(ef.Value) >= step {
					ef.Value -= uint8(step)
				}
			}
		},
	},
	volMytrilMagic: {
		rate: mytrilRateOther, weapons: true,
		check: func(d *Dispatcher, dest *world.Item, weapon bool) (bool, bool) {
			lo, hi := pick(weapon, 24, 6), pick(weapon, 36, 14)
			if !mytrilInRange(d.itemAbility(*dest, efMagic), lo, hi) {
				return false, false
			}
			// Two extra passes refuse a piece whose own magic effect is below
			// the floor or exactly at the cap. Both rewrite EF_MAGICADD as
			// EF_MAGIC on the way, even when they then refuse (kept for parity).
			for i := range dest.Effects {
				if ef := &dest.Effects[i]; ef.Effect == efMagic || ef.Effect == efMagicAdd {
					ef.Effect = efMagic
					if int(ef.Value) < lo {
						return false, true
					}
				}
			}
			for i := range dest.Effects {
				if ef := &dest.Effects[i]; ef.Effect == efMagic || ef.Effect == efMagicAdd {
					ef.Effect = efMagic
					if int(ef.Value) == hi {
						return false, true
					}
				}
			}
			return true, false
		},
		up: func(dest *world.Item, weapon bool, _ int) {
			if ef := firstEffect(dest, efMagic, efMagicAdd); ef != nil {
				ef.Effect = efMagic
				ef.Value = uint8(min(int(ef.Value)+pick(weapon, 4, 2), pick(weapon, 36, 14)))
			}
		},
		down: func(dest *world.Item, weapon bool, _ int) {
			if ef := firstEffect(dest, efMagic, efMagicAdd); ef != nil {
				ef.Effect = efMagic
				if step := pick(weapon, 4, 2); int(ef.Value) > step {
					ef.Value -= uint8(step)
				}
			}
		},
	},
	volMytrilDefense: {
		rate: mytrilRateDefense, weapons: false,
		check: func(_ *Dispatcher, dest *world.Item, _ bool) (bool, bool) {
			v, hi := 0, 70
			if ef := firstEffect(dest, efAc, efACAdd2); ef != nil {
				v = int(ef.Value)
				if ef.Effect == efAc {
					hi = 40
				}
			}
			return mytrilInRange(v, 15, hi), true
		},
		up: func(dest *world.Item, _ bool, _ int) {
			if ef := firstEffect(dest, efAc, efACAdd2); ef != nil {
				step, capV := 10, 70
				if ef.Effect == efAc {
					step, capV = 5, 40
				}
				ef.Value = uint8(min(int(ef.Value)+step, capV))
			}
		},
		down: func(dest *world.Item, _ bool, _ int) {
			if ef := firstEffect(dest, efAc, efACAdd2); ef != nil {
				step := 10
				if ef.Effect == efAc {
					step = 5
				}
				if int(ef.Value) > step {
					ef.Value -= uint8(step)
				}
			}
		},
	},
	volMytrilCritical: {
		rate: mytrilRateOther, weapons: true,
		// On a weapon both bounds are 0, so "dam >= 0" always refuses it.
		check: func(d *Dispatcher, dest *world.Item, weapon bool) (bool, bool) {
			return mytrilInRange(d.itemAbility(*dest, efCritical2), pick(weapon, 0, 50), pick(weapon, 0, 90)), true
		},
		up: func(dest *world.Item, weapon bool, slot int) {
			if ef := firstEffect(dest, efCritical, efCritical2); ef != nil {
				ef.Effect = efCritical2
				ef.Value += uint8(pick(weapon, 1, 10))
				// Parity: the cap is 90, but 0 on the pants slot (Equip[4]), so a
				// successful bar there zeroes the critical. A legacy bug, kept.
				capV := 90
				if weapon || slot == 4 {
					capV = 0
				}
				if int(ef.Value) > capV {
					ef.Value = uint8(capV)
				}
			}
		},
		down: func(dest *world.Item, _ bool, _ int) {
			if ef := firstEffect(dest, efCritical, efCritical2); ef != nil {
				ef.Effect = efCritical2
				if ef.Value > 10 {
					ef.Value -= 10
				}
			}
		},
	},
}

// useMytril ports the four bars. Every refusal resends the bar's slot.
func (d *Dispatcher) useMytril(w *world.World, s *world.Session, e *world.Entity, body protocol.MsgUseItemBody, src, vol int) {
	rule := mytrilRules[vol]
	resend := func() { d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src]) }

	slot := int(body.DestPos)
	weapon := slot == mytrilWeaponSlotRight || slot == mytrilWeaponSlotLeft
	lastSlot := mytrilWeaponSlotLeft
	if !rule.weapons {
		lastSlot = 5 // the Defesa bar refuses DestPos >= 6
	}
	if int(body.DestType) != world.ItemPlaceEquip || slot < 2 || slot > lastSlot {
		d.notify(w, s, NoticeOnlyToEquips)
		resend()
		return
	}
	dest := d.itemSlot(w, s, e, int(body.DestType), slot)
	if dest == nil {
		return
	}
	if itemSanc(*dest) < mytrilMinSanc || d.itemAbility(*dest, efMobType) != 1 {
		d.sendClientMessage(w, s, msgNeedRefine10)
		resend()
		return
	}
	if ok, say := rule.check(d, dest, weapon); !ok {
		if say {
			d.sendClientMessage(w, s, msgCantUpgradeThe)
		}
		resend()
		return
	}

	roll := w.Rand().Intn(mytrilRollRange)
	if roll > mytrilRollFold {
		roll -= mytrilRollFoldAmount
	}
	switch {
	case roll <= rule.rate:
		rule.up(dest, weapon, slot)
		d.refreshScore(e)
		d.sendScore(w, s, e)
		consumeOneItem(&e.Carry[src])
		d.sendSlot(w, s, world.ItemPlaceEquip, slot, *dest)
		d.playUnlockEmote(w, s)
		d.log.Info("useitem mytril success", "conn", s.Conn, "vol", vol, "item", dest.Index, "effects", dest.Effects)
	case w.Rand().Intn(mytrilDowngradeOdds) == 0:
		rule.down(dest, weapon, slot)
		consumeOneItem(&e.Carry[src])
		d.sendSlot(w, s, world.ItemPlaceEquip, slot, *dest)
		d.playUnlockEmote(w, s)
		d.log.Info("useitem mytril downgrade", "conn", s.Conn, "vol", vol, "item", dest.Index, "effects", dest.Effects)
	default:
		motion := mytrilMotionFailRobe
		if e.Equip[0].Index/10 != 0 {
			motion = mytrilMotionFail
		}
		d.sendRefineMotion(w, s, e.ID, motion, 0)
		consumeOneItem(&e.Carry[src])
		d.log.Info("useitem mytril fail", "conn", s.Conn, "vol", vol, "item", dest.Index)
	}
	// The client removed the bar optimistically; resync its real amount.
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
}
