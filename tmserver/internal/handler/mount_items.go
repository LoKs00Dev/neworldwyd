package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Catalisadores and Restauradores (_MSG_UseItem.cpp:5013-5185), EF_VOLATILE 94
// and 93, dropped on the mount in Equip[14]. Seven of each (Kapel, Acuban,
// Mencar, Birago, Yus, Makav, Alperath) match seven mount families.
//
// The legacy does not recompute the score after either; the Go does, because
// the mount's level feeds the score (mountBonusFor) and it would otherwise only
// show on the next unrelated refresh (same choice as useSeloDoGuerreiro).
const (
	volRestaurador  = 93
	volCatalisador  = 94
	catalisadorBase = 3344 // 3344..3350
	restauradorBase = 3351 // 3351..3357

	catalisadorMountBase = 2333 // dest->sIndex - 2333
	restauradorMountBase = 2363 // dest->sIndex - 2363
	mountGrowthStep      = 30   // baby (2330..2359) → adult (2360..2389)
	catalisadorLevelRoll = 20   // stEffect[1].cValue = rand()%20 + level
	restauradorMin       = 5    // stEffect[1].cValue must be in (5, 50)
	restauradorMax       = 50
)

const msgMountGrowth = "Crescimento da montaria foi finalizado." // _NN_Mount_Growth (255)

// mountFamily is the shared offset → family table of both blocks; an offset
// outside it is kept as is, so it can never match a 0..6 item family.
func mountFamily(off int) int {
	switch {
	case off >= 0 && off <= 2:
		return 0
	case off >= 3 && off <= 6 || off >= 8 && off <= 11:
		return 1
	case off == 7 || off == 12 || off == 24:
		return 2
	case off >= 13 && off <= 15:
		return 3
	case off >= 18 && off <= 20 || off == 25:
		return 4
	case off >= 21 && off <= 23:
		return 5
	case off >= 16 && off <= 17:
		return 6
	}
	return off
}

// mountItemTarget validates the drop on Equip[14] and the family match, saying
// _NN_Mount_Not_Match and resending the item on a mismatch.
func (d *Dispatcher) mountItemTarget(w *world.World, s *world.Session, e *world.Entity, body protocol.MsgUseItemBody, src, mountBase, itemBase int) *world.Item {
	if body.DestType != world.ItemPlaceEquip || body.DestPos != mountEquipSlot {
		d.sendClientMessage(w, s, msgMountNotMatch)
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
		return nil
	}
	mount := &e.Equip[mountEquipSlot]
	if mountFamily(int(mount.Index)-mountBase) != int(e.Carry[src].Index)-itemBase {
		d.sendClientMessage(w, s, msgMountNotMatch)
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
		return nil
	}
	return mount
}

// mountItemMotion is the closing SendEmotion(conn, 15|20, 0) of both blocks.
func (d *Dispatcher) mountItemMotion(w *world.World, s *world.Session, e *world.Entity) {
	motion := mytrilMotionFailRobe
	if e.Equip[0].Index/10 != 0 {
		motion = mytrilMotionFail
	}
	d.sendRefineMotion(w, s, e.ID, motion, 0)
}

// useCatalisador grows a baby mount into the adult one (sIndex + 30). The
// adult's stEffect[1] becomes {0, level + rand()%20} and stEffect[2].cValue 0.
// The legacy checks neither the baby's level nor its HP here.
func (d *Dispatcher) useCatalisador(w *world.World, s *world.Session, e *world.Entity, body protocol.MsgUseItemBody, src int) {
	mount := d.mountItemTarget(w, s, e, body, src, catalisadorMountBase, catalisadorBase)
	if mount == nil {
		return
	}
	mount.Index += mountGrowthStep
	mount.Effects[1].Value = uint8(w.Rand().Intn(catalisadorLevelRoll)) + mount.Effects[1].Effect
	mount.Effects[1].Effect = 0
	mount.Effects[2].Value = 0
	d.sendClientMessage(w, s, msgMountGrowth)
	// MountProcess(conn, 0) returns at once (see racao.go).
	d.mountItemMotion(w, s, e)
	d.sendSlot(w, s, world.ItemPlaceEquip, mountEquipSlot, *mount)
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	d.refreshScore(e)
	d.sendScore(w, s, e)
	w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
	d.log.Info("useitem catalizador", "conn", s.Conn, "mount", mount.Index, "effects", mount.Effects)
}

// useRestaurador raises a living adult mount's stEffect[1].cValue by 1..2
// while it sits in (5, 50).
func (d *Dispatcher) useRestaurador(w *world.World, s *world.Session, e *world.Entity, body protocol.MsgUseItemBody, src int) {
	mount := d.mountItemTarget(w, s, e, body, src, restauradorMountBase, restauradorBase)
	if mount == nil {
		return
	}
	if v := mount.Effects[1].Value; v >= restauradorMax || v <= restauradorMin || mountHP(*mount) <= 0 {
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
		return
	}
	mount.Effects[1].Value += uint8(w.Rand().Intn(2) + 1)
	d.mountItemMotion(w, s, e)
	d.sendSlot(w, s, world.ItemPlaceEquip, mountEquipSlot, *mount)
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	d.refreshScore(e)
	d.sendScore(w, s, e)
	w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
	d.log.Info("useitem restaurador", "conn", s.Conn, "mount", mount.Index, "effects", mount.Effects)
}

// Ômagos (_MSG_UseItem.cpp:1564-1685): EF_VOLATILE 16, items 2390..2419, level
// a living mount of their species by one; a baby that reaches its threshold
// grows into the adult, and an adult rolls BASE_GetGrowthRate first.
const (
	volOmago          = 16
	omagoBase         = 2390
	omagoHP           = 20000 // stEffect[0].sValue = 20000
	omagoFeed         = 100   // stEffect[2].cEffect = 100
	omagoAdultMaxLvl  = 120
	omagoDowngradeOdd = 5 // a failed adult roll loses a level on rand()%5 == 0
)

const (
	msgCantUpgradeMore = "N\xe3o \xe9 mais poss\xedvel aprimorar." // _NN_Cant_Upgrade_More (254)
	msgFailToRefine    = "Refina\xe7\xe3o falhou."                 // _NN_Fail_To_Refine (76)
)

// omagoGrowthRate is BASE_GetGrowthRate: the "Amagos" row of g_pSancRate
// (Basedef.cpp:68-75) by adult level / 10.
var omagoGrowthRate = [12]int{100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 80, 80}

// omagoKind maps a mount to the Ômago species it takes: Sleipnir (28) and
// Svadilfari (27) borrow another one's.
func omagoKind(mountIndex int16) int {
	m := int(mountIndex-babyMountLo) % 30
	switch m {
	case 28:
		return 21
	case 27:
		return 10
	}
	return m
}

// babyGrowsAt reports whether a baby mount at level grows into its adult
// (_MSG_UseItem.cpp:1651-1653).
func babyGrowsAt(index int16, level int) bool {
	switch {
	case index == 2330:
		return level >= 25
	case index == 2331:
		return level >= 50
	case index >= 2332 && index < adultMountLo:
		return level >= 100
	}
	return false
}

func (d *Dispatcher) useOmago(w *world.World, s *world.Session, e *world.Entity, body protocol.MsgUseItemBody, src int) {
	resend := func() { d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src]) }
	if body.DestType != world.ItemPlaceEquip || body.DestPos != mountEquipSlot {
		resend()
		return
	}
	mount := &e.Equip[mountEquipSlot]
	if mount.Index < babyMountLo || mount.Index >= babyMountGrowthHi || mountHP(*mount) <= 0 {
		resend()
		return
	}
	if omagoKind(mount.Index) != int(e.Carry[src].Index-omagoBase)%30 {
		d.sendClientMessage(w, s, msgMountNotMatch)
		resend()
		return
	}
	setMountHP(mount, omagoHP)
	mount.Effects[2].Effect = omagoFeed
	level := int(mount.Effects[1].Effect)
	adult := mount.Index >= adultMountLo
	if adult && level >= omagoAdultMaxLvl {
		// The HP/feed refill above stays, though the Ômago is not consumed.
		d.sendClientMessage(w, s, msgCantUpgradeMore)
		resend()
		d.processAdultMount(w, s, e, 0)
		return
	}
	if adult && w.Rand().Intn(101) > omagoGrowthRate[level/10] {
		d.mountItemMotion(w, s, e)
		d.sendClientMessage(w, s, msgFailToRefine)
		consumeOneItem(&e.Carry[src])
		resend()
		if w.Rand().Intn(omagoDowngradeOdd) == 0 && mount.Effects[1].Effect > 0 {
			mount.Effects[1].Effect--
		}
		d.processAdultMount(w, s, e, 0)
		// ProcessAdultMount sends the slot only when the HP changed.
		d.sendSlot(w, s, world.ItemPlaceEquip, mountEquipSlot, *mount)
		d.log.Info("useitem mount refine fail", "conn", s.Conn, "mount", mount.Index, "level", mount.Effects[1].Effect)
		return
	}
	level++ // LOCALSERVER would add 10
	mount.Effects[1].Effect = uint8(level)
	mount.Effects[2].Value = 1
	if babyGrowsAt(mount.Index, level) {
		mount.Index += mountGrowthStep
		mount.Effects[1].Value = uint8(w.Rand().Intn(catalisadorLevelRoll)) + mount.Effects[1].Effect
		mount.Effects[1].Effect = 0
		mount.Effects[2].Value = 0
		d.sendClientMessage(w, s, msgMountGrowth)
	}
	d.playUnlockEmote(w, s) // SendEmotion(conn, 14, 3)
	if mount.Index >= adultMountLo {
		d.processAdultMount(w, s, e, 0)
	}
	d.sendSlot(w, s, world.ItemPlaceEquip, mountEquipSlot, *mount)
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	d.refreshScore(e)
	d.sendScore(w, s, e)
	w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
	d.log.Info("useitem omago", "conn", s.Conn, "mount", mount.Index, "effects", mount.Effects)
}

// processAdultMount is ProcessAdultMount(conn, hpLost) (Server.cpp:4718-4750) for
// an adult in Equip[14]: the mount loses hpLost, an unfed mount loses its HP, and
// the HP is capped at the adult template's MaxHp (mSummon.Mob[midx+10]).
// UNVERIFIED: without that BaseSummon template the cap is skipped.
func (d *Dispatcher) processAdultMount(w *world.World, s *world.Session, e *world.Entity, hpLost int) {
	mount := &e.Equip[mountEquipSlot]
	if mount.Index < adultMountLo || mount.Index >= babyMountGrowthHi {
		return
	}
	before := int(mountHP(*mount))
	if mount.Effects[2].Effect == 0 && before > 0 {
		before = 0 // the legacy zeroes it before reading MHp
	}
	hp := max(before-hpLost, 0)
	id := int(mount.Index-adultMountLo) + adultMountSummonBase
	if id < len(d.summonMobs) && d.summonMobs[id] != nil {
		if maxHP := int(protocol.ParseMobBasics(d.summonMobs[id]).MaxHp); hp >= maxHP {
			hp = maxHP
		}
	}
	setMountHP(mount, int16(hp))
	if hp <= 0 {
		mount.Effects[2].Effect = 0
	}
	if (before <= 0) != (hp <= 0) {
		d.sendEquipVisual(w, s, e) // SendEquip(conn, 0)
	}
	if hp != before {
		d.sendSlot(w, s, world.ItemPlaceEquip, mountEquipSlot, *mount)
	}
}

// mountAbsorb splits a hit on the rider of a live adult mount (2360..2389):
// the rider keeps 3/4 (at least 1) and the rest is returned as the mount's
// share (ProcessSecMinTimer.cpp:2299-2309, _MSG_Attack.cpp:1522-1530).
func mountAbsorb(target *world.Entity, dmg int) (rider, mountLoss int) {
	m := target.Equip[mountEquipSlot]
	if !world.IsPlayer(target.ID) || m.Index < adultMountLo || m.Index >= babyMountGrowthHi || mountHP(m) <= 0 {
		return dmg, 0
	}
	rider = max(dmg*3/4, 1)
	return rider, dmg - rider
}

const msgMountDied = "Sua montaria morreu de fome." // _NN_Mount_died (264)

// tickMountFeed is the hunger step of RegenMob (Server.cpp:4895-4924): a live
// mount loses 4 feed (the legacy `sIndex - 2330 % 30` is always > 15); at 1 or
// less it dies of hunger (HP 0, feed 0).
func (d *Dispatcher) tickMountFeed(w *world.World, s *world.Session, e *world.Entity) {
	mount := &e.Equip[mountEquipSlot]
	if mount.Index < babyMountLo || mount.Index >= babyMountGrowthHi || mountHP(*mount) <= 0 {
		return
	}
	if feed := int(mount.Effects[2].Effect) - 4; feed > 1 {
		mount.Effects[2].Effect = uint8(feed)
	} else {
		setMountHP(mount, 0)
		mount.Effects[2].Effect = 0
		d.sendClientMessage(w, s, msgMountDied)
		d.sendEquipVisual(w, s, e)
		d.refreshScore(e)
		d.sendScore(w, s, e)
	}
	d.sendSlot(w, s, world.ItemPlaceEquip, mountEquipSlot, *mount)
}
