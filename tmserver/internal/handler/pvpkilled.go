package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/level"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/worldevents"
)

// Legacy: GetFunc.cpp:2197-2229.
// Kill-streak clamps (GetFunc.cpp SetCurKill/SetTotKill).
const (
	maxCurKill = 200
	maxTotKill = 32767
)

// guildArenaDeathItem drops where a player dies in a guild war area (MobKilled.cpp:3173).
const guildArenaDeathItem = 431

// pkPointMin/pkPointMax are the legacy SetPKPoint clamp bounds (GetFunc.cpp:
// value<1→1, value>150→150); 0 is reserved to mean "never persisted" (see
// completeCharacterLogin).
const (
	pkPointMin uint8 = 1
	pkPointMax uint8 = 150
)

// pvpKilled runs the death penalties for a player slain by another player
// (MobKilled.cpp "#pragma region PvP", issue #210). This is a straight-line port
// of the reliably-extractable formulas only — MobKilled.cpp's actual PvP branch
// is riddled with what looks like a decompiler artifact (an orphaned, brace-less
// `if` on a coordinate check that appears to swallow the entire arena/exp/
// CurKill block), so this mirrors mobKilled's clean linear style instead of
// replicating that control flow.
//
// Geography (issue #421): a death inside a city or a guild war area (victim's
// position, BASE_GetArena/BASE_GetVillage) takes the legacy arena branch — the
// victim keeps their EXP and gets _NN_In_Arena_No_Exp_Loss, and the killer pays
// the arena CP rate (pvpLostPkZone). Everywhere else takes the field branch.
// The orphaned `if (killed_x == 1 && killed_y == 31)` sets ZoneUnk (its body was
// lost in decompilation), so a death on map block (1,31) — the duel arena —
// takes the arena branch too (mapPKZone, issue #427).
//
// Deferred/UNVERIFIED (documented, not ported — see the plan for issue #210):
//   - Castle-siege AtWar bypass (guild, kingdom and tower wars are covered).
//   - SameClan streak quirks (arena branch).
//   - #ifdef PKDrop item-loss-on-death — disabled in the reference build
//     (Basedef.h:89, `//#define PKDrop`); intentionally not ported.
//   - DEADPOINT is always on (the shipped gameconfig); the EXP loss is banked
//     in ExpHold like the legacy extra.Hold (bankDeathExp).
func (d *Dispatcher) pvpKilled(w *world.World, killer, victim *world.Entity) {
	ks := w.Session(killer.ID)
	vs := w.Session(victim.ID)
	// The victim's client enters the death state (return-to-city dialog) on
	// this MSG_CNFMobKill (MobKilled.cpp:3129), before the penalties.
	sendMobKill(w, victim, killer.ID)
	d.kingdomWarKillPoint(killer, victim)
	if world.PvPZone(victim.X, victim.Y) || mapPKZone(victim.X, victim.Y) {
		d.pvpKilledInZone(w, ks, vs, killer, victim)
	} else {
		d.pvpKilledInField(w, ks, vs, killer, victim)
	}

	// Kill-streak bookkeeping.
	if killer.CurKill < maxCurKill {
		killer.CurKill++
	}
	if killer.TotKill < maxTotKill {
		killer.TotKill++
	}
	victim.CurKill = 0

	if ks != nil {
		d.broadcastPKState(w, ks, killer)
	}
	if vs != nil {
		d.broadcastPKState(w, vs, victim)
	}
}

// mapPKZone reports whether (x,y) lies on map block (1,31), the legacy ZoneUnk
// (MobKilled.cpp:3095 `killed_x = TargetX / 128`, :3131). Read literally, the
// body-less `if` would nest the whole arena block inside (1,31) and silence
// Armia's arena too; the adopted reading is that (1,31) sets ZoneUnk, which the
// duel arena (x 142–195, y 4007–4082) falls inside entirely.
func mapPKZone(x, y int16) bool {
	return x/128 == 1 && y/128 == 31
}

// pvpKilledInZone is the legacy arena branch (MobKilled.cpp:3131-3228): no EXP
// loss, no victim PKPoint recovery, and — unless the victim was already Guilty —
// the killer loses CP at the arena rate, announced with _DD_PKPointMinus even
// when the loss rounds to 0 (the legacy sends it inside `if (!killed_guilty)`).
// The arena branch does not consult AtWar.
func (d *Dispatcher) pvpKilledInZone(w *world.World, ks, vs *world.Session, killer, victim *world.Entity) {
	if vs != nil {
		d.sendClientMessage(w, vs, inArenaNoExpLoss)
	}
	// A death inside a guild war area drops item 431 on the victim's cell
	// (MobKilled.cpp:3168-3176): SetItemBonus(item, 0, 0, 0), then rand()%4.
	if world.Arena(victim.X, victim.Y) >= 0 {
		it := world.Item{Index: guildArenaDeathItem}
		refine.ItemBonus(&it, 0, false, 0, d.bonusItem(it.Index), w.Rand().Rand)
		d.dropToGround(w, it, victim.X, victim.Y, int16(w.Rand().Intn(4)))
	}
	if pkGuilty(victim) {
		return
	}
	lost := pvpLostPkZone(victim.PKPoint)
	killer.PKPoint = clampPKPoint(int(killer.PKPoint) + lost)
	if ks != nil {
		// The legacy prints the negative Lostpk as-is ("Menos_-9").
		d.sendClientMessage(w, ks, fmt.Sprintf(pkPointMinus, int(killer.PKPoint)-75, lost))
	}
}

// pvpKilledInField is the open-field branch: EXP loss for the victim, the
// field CP rate for the killer, and the victim's PKPoint recovery.
func (d *Dispatcher) pvpKilledInField(w *world.World, ks, vs *world.Session, killer, victim *world.Entity) {
	// The kingdom, tower and castle wars also count as war (MobKilled.cpp:3118-3125).
	atWar := d.guildsAtWar(killer.Guild, victim.Guild) || d.rvr.status() || d.events.tower.Phase() != worldevents.TowerIdle || d.castleWarMap(victim.X, victim.Y)

	// Kingdom war pair (clan 7 vs 8; the legacy calls it SameClan): its own CP
	// rate and an EXP bonus on the victim's streak (MobKilled.cpp:3105, 3235).
	enemies := enemyKingdoms(killer.Clan, victim.Clan)

	loss := pvpExpLoss(victim.Level, victim.ClassMaster, victim.PKPoint)
	if enemies {
		loss += int64(victim.CurKill) * loss / 4
	}
	loss = min(loss, pvpMaxExpLoss)
	// Mortals below FREEEXP lose nothing (MobKilled.cpp:3248).
	protected := victim.ClassMaster == classMasterMortal && victim.Level < 35
	if loss > 0 && !protected {
		d.bankDeathExp(victim, loss)
		d.sendDeathExpNotice(w, vs, victim, loss)
		if vs != nil {
			d.sendEtc(w, vs, victim) // MobKilled.cpp:3261
		}
	} else if protected {
		d.sendDeathExpNotice(w, vs, victim, 0)
	}

	lost := pvpLostPk(victim.PKPoint, pkGuilty(victim), atWar)
	switch {
	case lost == 0:
	case enemies:
		lost = pvpLostPkZone(victim.PKPoint) // the /-20 rate (MobKilled.cpp:3280)
	case wearsAndarilhoCape(killer) || wearsAndarilhoCape(victim):
		lost *= 3 // MobKilled.cpp:3329
	}
	if lost != 0 {
		killer.PKPoint = clampPKPoint(int(killer.PKPoint) + lost)
		if ks != nil {
			d.sendChatText(w, ks, notifyPKPointDelta(killer.PKPoint, lost))
		}
	}
	if victim.PKPoint < pkPointNeutral && !atWar {
		victim.PKPoint++
		if vs != nil {
			d.sendChatText(w, vs, notifyPKPointDelta(victim.PKPoint, 1))
		}
	}
	if enemies {
		d.kingdomWarRespawn(w, vs, victim)
	}
}

// pvpExpLoss is the victim's EXP loss on a PvP death (MobKilled.cpp "Lose EXP"
// region): a tiered per-level divisor of the exp span between the victim's
// current and next level, scaled by how chaotic the victim already was, then a
// flat /6.
func pvpExpLoss(victimLevel int32, victimClassMaster uint8, victimPKPoint uint8) int64 {
	nextExp := level.NextLevelExpTier(victimLevel, victimClassMaster)
	curExp := level.NextLevelExpTier(victimLevel-1, victimClassMaster)
	alpha := nextExp - curExp
	delta := alpha / 20
	switch {
	case victimLevel >= 250:
		delta = alpha / 100
	case victimLevel >= 200:
		delta = alpha / 85
	case victimLevel >= 150:
		delta = alpha / 70
	case victimLevel >= 100:
		delta = alpha / 55
	case victimLevel >= 90:
		delta = alpha / 50
	case victimLevel >= 80:
		delta = alpha / 45
	case victimLevel >= 70:
		delta = alpha / 40
	case victimLevel >= 60:
		delta = alpha / 35
	case victimLevel >= 50:
		delta = alpha / 30
	case victimLevel >= 40:
		delta = alpha / 25
	case victimLevel >= 30:
		delta = alpha / 22
	}
	if delta < 0 {
		delta = 0
	}
	if delta > 150000 {
		delta = 150000
	}
	if victimPKPoint > 10 && victimPKPoint <= 25 {
		delta *= 3
	} else {
		delta *= 5
	}
	return delta / 6
}

// pvpLostPk is the killer's PKPoint change for landing a PvP kill
// (MobKilled.cpp:3316-3334, "PK Drop - CP"): scaled by how chaotic the victim
// already was, clamped to [-9,0], and zeroed entirely against an already-guilty
// victim or during a guild war.
func pvpLostPk(victimPKPoint uint8, victimGuilty, atWar bool) int {
	if victimGuilty || atWar {
		return 0
	}
	return clampLostPk(3 * int(victimPKPoint) / -25)
}

// pvpLostPkZone is the killer's PKPoint change for a kill inside a city or a
// guild war area (MobKilled.cpp arena branch): the /-20 rate instead of the
// field's /-25, clamped to [-9,0]. The Guilty check is the caller's.
func pvpLostPkZone(victimPKPoint uint8) int {
	return clampLostPk(3 * int(victimPKPoint) / -20)
}

func clampLostPk(lost int) int {
	if lost < -9 {
		lost = -9
	}
	if lost > 0 {
		lost = 0
	}
	return lost
}

// clampPKPoint enforces the legacy SetPKPoint write bounds (GetFunc.cpp:
// [1,150]) — 0 is reserved to mean "never persisted" elsewhere in this code, so
// arithmetic must never produce it.
// Legacy: SetPKPoint (GetFunc.cpp:2271-2285).
func clampPKPoint(v int) uint8 {
	if v < int(pkPointMin) {
		return pkPointMin
	}
	if v > int(pkPointMax) {
		return pkPointMax
	}
	return uint8(v)
}

// guildsAtWar reports mutual guild war (the only AtWar bypass implemented;
// MobKilled.cpp:3113-3125's guild-war check), mirroring the legacy double-check
// against d.guildWars (guild_state.go).
func (d *Dispatcher) guildsAtWar(a, b uint16) bool {
	if a == 0 || b == 0 {
		return false
	}
	return d.guildWars[a] == b && d.guildWars[b] == a
}

// pvpMaxExpLoss caps the field EXP loss (MobKilled.cpp:3238 deltaexp > 30000).
const pvpMaxExpLoss = 30000

// enemyKingdoms reports the Hekalotia/Akelonia pair.
func enemyKingdoms(a, b uint8) bool {
	return a == clanHekalotia && b == clanAkelonia || a == clanAkelonia && b == clanHekalotia
}

// wearsAndarilhoCape reports Manto do Andarilho/Aventureiro (548/549), which
// triple the field CP penalty for either side.
func wearsAndarilhoCape(e *world.Entity) bool {
	idx := e.Equip[capeEquipSlot].Index
	return idx == 548 || idx == 549
}
