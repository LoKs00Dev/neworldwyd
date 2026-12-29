package handler

import (
	"encoding/binary"
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/level"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/loot"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// coinCap is the total-gold overflow guard (game-rules.md §7, MobKilled.cpp:2715).
const coinCap = 2_000_000_000

// expPanelDefaultColor is TNColor::Default from Basedef.h. The alpha byte is
// required by the unmodified client; RGB alone leaves the panel text invisible.
const expPanelDefaultColor uint32 = 0xFFCCAAFF

// Other TNColor values (Basedef.h:602).
const (
	colorYellow      uint32 = 0xFFFFFF00
	colorGolden      uint32 = 0xFFFEAA00
	colorGreenYellow uint32 = 0xFFADFF2F
	colorWhite       uint32 = 0xFFFFFFFF
)

// Level-up effect (captura-wyd-levelup.md §7): MSG_Motion with these values is the
// client-side level-up animation/sound.
const (
	motionLevelUp     = 14
	motionLevelUpParm = 3
)

// babyMountLevelCap is the mount-growth ceiling from MobKilled.cpp:296.
const (
	babyMountGrowthHi = 2390
	babyMountLevelCap = 100
)

// mobKilled runs the death rewards for a mob slain by a player or a player's
// summon (game-rules.md §1-2, MobKilled.cpp). This batch implements the exact
// drop rolls (gold §2.1 and per-slot item §2.2 using the real g_pDropRate table).
// The mob's Carry is its loot table.
//
// UNVERIFIED / deferred: the
// _MSG_CNFMobKill kill confirmation. Water Scroll regions use their dedicated
// legacy distribution below.
func (d *Dispatcher) mobKilled(w *world.World, killer, mob *world.Entity) {
	if d.mobDeathSave(w, killer, mob) {
		return
	}
	if d.kingdomTowerKilled(w, mob) {
		return
	}
	// Record the event even if a summon owner disconnected before the kill.
	// Refill auxiliaries after DespawnMob releases their population slot.
	defer d.kefraMobKilled(w, mob, killer)
	d.kingdomKingKilled(w, mob)
	d.castleGateKilled(w, mob)
	// Observability for in-game EXP checks: every kill a player is credited for,
	// with the mob's template level/EXP, so a "no EXP" report can be told apart
	// from "the mob never died".
	if world.IsPlayer(killer.ID) || killer.Summoner != 0 {
		d.log.Info("mob killed", "killer", killer.Name, "killer_level", killer.Level,
			"class_master", killer.ClassMaster, "mob", mob.Name, "mob_level", mob.Level,
			"mob_exp", mob.Exp, "x", killer.X, "y", killer.Y)
	}
	reward := killer
	if killer.Summoner != 0 {
		d.growBabyMountOnKill(w, killer, mob)
		owner := w.Entity(killer.Summoner)
		mode, ok := w.SessionMode(killer.Summoner)
		if owner == nil || !world.IsPlayer(owner.ID) || !ok || mode != world.UserPlay {
			sendDieAction(w, mob)
			w.DespawnMob(mob.ID, 1)
			d.nightmareMobKilled(w, mob)
			return
		}
		reward = owner
	}
	if d.towerKilled(w, reward, mob) {
		return
	}
	d.castleBossKilled(w, reward, mob)
	d.waterMobKilled(w, reward, mob)
	d.cartaMobKilled(w, mob)
	d.runeQuestMobKilled(w, reward, mob)
	// The reward target is a player, so its entity id equals its connection slot;
	// the session is needed for gold/level-up packets (nil if it disconnected).
	ks := w.Session(reward.ID)
	// Nightmare's legacy death script draws DieSay and regenerates BEFORE
	// rolling loot (MobKilled.cpp:1430,1882,2693). Keep the dying mob counted
	// until the final despawn: GenerateMob's population clamp depends on it.
	nightmareDeath := world.NightmareGenerator(int(mob.GenIndex)) >= 0
	if nightmareDeath {
		sendDieAction(w, mob)
		d.nightmareMobKilled(w, mob)
	}

	// Gold drop → reward target's coin (clamped). The new total is pushed to the target's
	// client (MSG_UpdateEtc); otherwise the gain isn't visible until relog.
	if gold := loot.GoldDrop(w.Rand(), int(mob.Level), int(mob.Coin)); gold > 0 {
		// Over 2G the gold is refused with a notice, not capped (MobKilled.cpp:2706-2715).
		if int64(reward.Coin)+int64(gold) > coinCap {
			if ks != nil {
				d.notify(w, ks, NoticeCantGetMore2G)
			}
		} else {
			reward.Coin += int32(gold)
			if ks != nil {
				d.sendEtc(w, ks, reward)
			}
		}
	}

	// Experience → rewarder and its party in range. The raw total reaches the client via the attack
	// handler's MSG_Attack echo (CurrentExp); grantExp also applies any level-ups.
	// Clan 4 mobs never award EXP: the legacy wraps the whole distribution in
	// `MOB.Clan != 4` (MobKilled.cpp:402); gold and drops sit outside that gate.
	if mob.Clan != 4 {
		d.dailyQuestKill(w, ks, reward, mob)
	}
	if mob.Clan != 4 && !d.grantNightmareExp(w, reward, mob) && !d.grantWaterExp(w, reward, mob) {
		d.grantExp(w, ks, killer, reward, mob)
	}

	d.generatorKill(w, ks, reward, mob)

	d.tryWorldEventDrop(w, reward, mob)

	// Item drop: each occupied loot slot rolls against its g_pDropRate odds.
	for slot := 0; slot < len(mob.Carry); slot++ {
		it := mob.Carry[slot]
		// MobKilled.cpp only admits real droppable catalog entries here. Low
		// indices are internal/legacy objects and 454 is explicitly suppressed.
		// Server rule, not legacy: the Bolsa da Sorte no longer drops.
		if it.Index <= 390 || int(it.Index) >= maxItemList || it.Index == 454 || it.Index == itemBolsaDaSorte {
			continue
		}
		rate := loot.ScaleDropRate(slot, loot.EffectiveDropRate(slot, int(reward.EquipDropBonus), int(mob.Level)), d.effectiveDropRatePct())
		if loot.Drops(w.Rand(), rate) {
			// SetItemBonus(item, mob level, 0, DropBonus) (MobKilled.cpp:2867).
			refine.ItemBonus(&it, int(mob.Level), false, int(reward.EquipDropBonus), d.bonusItem(it.Index), w.Rand().Rand)
			// Ordinary legacy mob loot goes through PutItem: it is delivered
			// directly to the killer's Carry and synchronized with SendItem. It is
			// not a floor object and therefore must not use CreateGroundItem.
			if !d.castleKeyDrop(w, reward, it) && !d.fairyLoot(w, ks, reward, &it) {
				d.putMobDrop(w, reward, it)
			}
			if slot >= 8 && slot <= 10 {
				slot = 11 // one drop among these resumes at slot 12 (MobKilled.cpp:2893)
			}
		}
	}
	d.terraMisticaKill(w, ks, reward, mob)

	gen := int(mob.GenIndex)
	if w.Entity(mob.ID) != mob {
		// A rune track hook already deleted it (the Lich cleanup), and its slot
		// may hold a fresh spawn: keep only the DieSay draw.
		w.Rand().Intn(4)
	} else {
		if !nightmareDeath {
			sendDieAction(w, mob)
		}
		sendMobKill(w, mob, killer.ID)

		// Despawn: tell in-view clients the mob died (RemoveMob, type 1 = death) and
		// free its grid cell + entity slot, so the corpse disappears and it can't be
		// retargeted. Without this the client keeps rendering the dead mob.
		w.DespawnMob(mob.ID, 1)
	}
	d.runeQuestMobRemoved(w, reward, gen)
}

// putMobDrop mirrors legacy PutItem for common mob loot. A full accessible Carry
// loses the rolled item and receives the same no-space notification; there is no
// fallback to the ground.
func (d *Dispatcher) putMobDrop(w *world.World, reward *world.Entity, it world.Item) bool {
	if reward == nil {
		return false
	}
	slot := firstEmptyAccessibleCarry(reward)
	if slot < 0 {
		if s := w.Session(reward.ID); s != nil {
			d.notify(w, s, NoticeNoSpaceToTrade)
		}
		return false
	}
	reward.Carry[slot] = it
	if s := w.Session(reward.ID); s != nil {
		d.sendSlot(w, s, world.ItemPlaceCarry, slot, it)
	}
	return true
}

func (d *Dispatcher) growBabyMountOnKill(w *world.World, killer, mob *world.Entity) {
	if !babyMountKillEligible(killer, mob) {
		return
	}
	owner := w.Entity(killer.Summoner)
	if owner == nil {
		return
	}
	if m, ok := w.SessionMode(owner.ID); !ok || m != world.UserPlay {
		return
	}
	mount := &owner.Equip[mountEquipSlot]
	changed, leveled := applyBabyMountKill(mount, int(mob.Level))
	if !changed {
		return
	}
	if s := w.Session(owner.ID); s != nil {
		if leveled {
			d.notify(w, s, NoticeMountLevel)
		}
		d.sendSlot(w, s, world.ItemPlaceEquip, mountEquipSlot, *mount)
	}
}

func babyMountKillEligible(killer, mob *world.Entity) bool {
	return killer != nil &&
		mob != nil &&
		killer.ID >= world.MaxUser &&
		killer.Clan == summonClan &&
		killer.Summoner > 0 &&
		killer.Summoner < world.MaxUser &&
		killer.EquipVisual[0] >= babyMountFaceLo &&
		killer.EquipVisual[0] <= babyMountFaceHi &&
		!world.IsPlayer(mob.ID) &&
		mob.Clan != summonClan
}

func applyBabyMountKill(mount *world.Item, mobLevel int) (changed, leveled bool) {
	if mount == nil || mount.Index < babyMountLo || mount.Index >= babyMountGrowthHi {
		return false, false
	}
	xp := mount.Effects[1].Effect
	if int(xp) >= mobLevel || xp >= babyMountLevelCap {
		return false, false
	}
	growth := mount.Effects[2].Value + 1
	if growth < babyMountGrowthThreshold(*mount) {
		mount.Effects[2].Value = growth
		return true, false
	}
	mount.Effects[2].Value = 1
	mount.Effects[1].Effect = xp + 1
	return true, true
}

func babyMountGrowthThreshold(mount world.Item) uint8 {
	xp := mount.Effects[1].Effect
	switch mount.Index {
	case 2330:
		return xp + 25
	case 2331:
		return xp + 35
	case 2332:
		return xp + 45
	case 2333:
		return xp + 55
	case 2334:
		return xp + 65
	case 2335:
		return xp + 75
	default:
		return xp + 100
	}
}

// sendMobKill is the legacy GridMulticast of MSG_CNFMobKill (MobKilled.cpp:1435):
// every in-view player gets its OWN Exp (SendFunc.cpp:1028-1031), which the
// client uses for the EXP gain, with its own Hold debt (SendFunc.cpp:1031).
func sendMobKill(w *world.World, mob *world.Entity, killerID int) {
	w.ForEachInViewAt(mob.X, mob.Y, -1, func(s *world.Session, e *world.Entity) {
		w.SendTo(s, protocol.Header{Type: protocol.MsgCNFMobKill, ID: protocol.IDScene},
			protocol.EncodeCNFMobKillBody(int32(e.ExpHold), uint16(mob.ID), uint16(killerID), e.Exp))
	})
}

func sendDieAction(w *world.World, mob *world.Entity) {
	if mob == nil {
		return
	}
	say := w.Rand().Intn(4) // MobKilled.cpp draws DieSay after rewards, before DeleteMob.
	gen := w.GeneratorAt(int(mob.GenIndex))
	if gen == nil || mob.Leader != 0 || gen.DieAction[say] == "" {
		return
	}
	sendMobChat(w, mob.ID, gen.DieAction[say])
}

// grantExp awards solo PvE experience to the killer and applies any resulting
// level-ups (captura-wyd-levelup.md, CMob::CheckGetLevel). The gain is
// GetExpApply-scaled by the attacker↔target level ratio; the total is clamped to
// the curve ceiling. Each level raises MaxHp/MaxMp by the per-class increment,
// refills HP/MP, and recomputes the free attribute points (BASE_GetBonusScorePoint
// — idempotent from level+stats, so it need not be persisted). On a level gain the
// killer's client gets a fresh score and the level-up effect, with the effect also
// shown to in-view players.
//
// Party (MobKilled.cpp:335-338, :434-441, :1272): the leader comes from the
// attacker BEFORE the summon→owner swap, so a summon of a non-leader rewards
// only its owner, as in the legacy. The leader's PartyList and then the leader
// each get a full reward of their own when alive and within HALFGRID of the
// killer (no split). The killer's level caps each reward and its exp bonus
// applies to all (level.PartyExpReward).
//
// The per-level reward items (DoItemLevel) come from levelUps.
func (d *Dispatcher) grantExp(w *world.World, ks *world.Session, attacker, killer, mob *world.Entity) {
	leader := killer
	if attacker.Leader > 0 {
		if e := w.Entity(attacker.Leader); e != nil && world.IsPlayer(e.ID) {
			leader = e
		}
	}
	ids := append(append([]int(nil), leader.PartyList[:]...), leader.ID)
	seen := make(map[int]bool, len(ids))
	bonus := d.expBonus(killer)
	for _, id := range ids {
		if !world.IsPlayer(id) || seen[id] {
			continue
		}
		seen[id] = true
		e, s := killer, ks
		if id != killer.ID {
			e = w.Entity(id)
			s = w.Session(id)
			if s == nil || s.Mode != world.UserPlay {
				continue
			}
		}
		if e == nil || e.HP <= 0 || abs(int(e.X)-int(killer.X)) > partyExpRange || abs(int(e.Y)-int(killer.Y)) > partyExpRange {
			continue
		}
		var gain int64
		if d.trainingFieldBonus(w, e, mob) {
			gain = level.TrainingFieldPartyExpReward(mob.Exp, e.Level, killer.Level, mob.Level, e.ClassMaster, bonus, d.fieldExp)
		} else {
			gain = level.PartyExpReward(mob.Exp, e.Level, killer.Level, mob.Level, e.ClassMaster, bonus, d.expEvents)
		}
		d.applyMobExp(w, s, e, gain)
	}
}

// partyExpRange is HALFGRIDX/HALFGRIDY (Basedef.h): a member farther than this
// from the killer on either axis gets nothing (MobKilled.cpp:1272).
const partyExpRange = 16

// trainingFieldTopLevel is the first stored level the training grounds refuse
// (_MSG_Action.cpp:215 blocks Level >= 35, i.e. displayed 36+); the field bonus
// stops at the same edge.
const trainingFieldTopLevel = 35

// trainingFieldBonus reports whether a kill earns the training-grounds EXP
// multiplier (issue #383): the mob came from a generator on an AttributeMap
// 0x80 cell and the killer is a mortal the field still admits.
func (d *Dispatcher) trainingFieldBonus(w *world.World, killer, mob *world.Entity) bool {
	if d.fieldExp <= 0 || killer.ClassMaster != classMasterMortal || killer.Level >= trainingFieldTopLevel {
		return false
	}
	gen := w.GeneratorAt(int(mob.GenIndex))
	return gen != nil && gen.TrainingField
}

// applyMobExp applies an already calculated PvE reward without recalculating bonuses.
func (d *Dispatcher) applyMobExp(w *world.World, ks *world.Session, killer *world.Entity, gain int64) {
	if archExpLocked(killer) {
		d.log.Info("exp blocked: arch level lock (Lindy)", "name", killer.Name, "level", killer.Level)
		return
	}
	if gain <= 0 {
		d.log.Info("exp zero", "name", killer.Name, "level", killer.Level, "class_master", killer.ClassMaster)
		return
	}
	if d.expRatePct > 0 {
		gain = max(gain*int64(d.expRatePct)/100, 1)
	}
	// Kill EXP pays the death debt first; only the rest reaches Exp
	// (MobKilled.cpp:557-571).
	if killer.ExpHold > 0 {
		paid := min(gain, killer.ExpHold)
		killer.ExpHold -= paid
		gain -= paid
		if gain == 0 {
			d.log.Info("exp paid hold", "name", killer.Name, "paid", paid, "hold", killer.ExpHold)
			return
		}
	}
	previousExp := killer.Exp
	killer.Exp += gain
	if killer.Exp > level.MaxExp {
		killer.Exp = level.MaxExp
	}
	d.log.Info("exp granted", "name", killer.Name, "class_master", killer.ClassMaster,
		"level", killer.Level, "gain", gain, "exp", killer.Exp)
	if applied := killer.Exp - previousExp; applied > 0 && ks != nil {
		sendExpPanel(w, ks, applied)
	}

	// No MSG_UpdateEtc here: the legacy sends none per kill. The client learns
	// the new EXP from MSG_CNFMobKill (sendMobKill) and shows the gain as the
	// difference, so an Etc sent first would zero that gain on screen.
	// Level-up handling still sends its own Etc.
	if applied := killer.Exp - previousExp; applied > 0 {
		d.applyLevelUps(w, ks, killer)
	}
}

// grantDirectExp awards a fixed, already-calculated amount. Quest rewards must
// not pass through monster level scaling, equipment bonuses, or EXP events.
func (d *Dispatcher) grantDirectExp(w *world.World, s *world.Session, e *world.Entity, gain int64) int64 {
	if archExpLocked(e) {
		return 0
	}
	if gain <= 0 {
		return 0
	}
	previous := e.Exp
	e.Exp += gain
	if e.Exp > level.MaxExp {
		e.Exp = level.MaxExp
	}
	applied := e.Exp - previous
	if applied <= 0 || s == nil {
		return applied
	}
	sendExpPanel(w, s, applied)
	if !d.applyLevelUps(w, s, e) {
		d.sendEtc(w, s, e)
	}
	motion := protocol.EncodeMotion(motionLevelUp, motionLevelUpParm)
	w.Send(s, protocol.MsgMotion, motion)
	w.BroadcastInView(e.ID, protocol.MsgMotion, motion)
	return applied
}

// archExpLocked uses >= so characters that bypassed a lock before issue #327
// cannot keep progressing until Lindy completes their missing unlocks.
func archExpLocked(e *world.Entity) bool {
	return e.ClassMaster == classMasterArch && ((e.Level >= 354 && e.ArchLv355 == 0) || (e.Level >= 369 && e.ArchLv370 == 0))
}

// celestialLevelLocked is the CheckGetLevel gate at levels 39/89 (CMob.cpp:1107):
// only ClassMaster CELESTIAL waits for /destravar40 and /destravar90. CELESTIALCS
// and SCELESTIAL pass freely in the legacy.
func celestialLevelLocked(e *world.Entity) bool {
	return e.ClassMaster == classMasterCelestial &&
		((e.Level == 39 && e.CelLv40 == 0) || (e.Level == 89 && e.CelLv90 == 0))
}

// isCelestialTier reports whether the tier rides the Celestial curve (g_pNextLevel_2)
// and cap (MAX_CLEVEL): CELESTIAL/CELESTIALCS/SCELESTIAL (CMob.cpp:1085).
func isCelestialTier(classMaster uint8) bool {
	return classMaster == classMasterCelestial ||
		classMaster == classMasterCelestialCS ||
		classMaster == classMasterSCelestial
}

// applyLevelUps ports CMob::CheckGetLevel after Exp has already been raised to the
// desired total. It is tier-aware: Mortal/Arch ride g_pNextLevel to MAX_LEVEL and
// gain skill/special points per level; Celestial tiers ride g_pNextLevel_2 to
// MAX_CLEVEL, gain only AC + attribute points, and stay gated at levels 40/90 until
// /destravar40 and /destravar90 set the flags (CMob.cpp:1107, 1121-1151). Shared by
// kill EXP, quest EXP, Ehre and the Celestial reset; each level reached also
// runs SetCircletSubGod, as the legacy does after CheckGetLevel returns 4
// (SendFunc.cpp:1039, _MSG_UseItem.cpp:2393/2431/2471/3599,
// _MSG_CombineItemEhre.cpp:165).
func (d *Dispatcher) applyLevelUps(w *world.World, s *world.Session, e *world.Entity) bool {
	return d.levelUps(w, s, e, true)
}

// applyLevelUpsWithoutCirclet is applyLevelUps for the legacy level checks that
// never call SetCircletSubGod: Poeira de Fada (_MSG_UseItem.cpp:1019/1036),
// the attacker's own check after a heal (_MSG_Attack.cpp:1764) and the GM exp
// command (imple.cpp:159). A Sub-Celestial that reaches 120/150/180/199 there
// keeps its AddNNN flag at 0 and, since the add only fires at that exact level,
// never gets that diadem add (issue #409).
func (d *Dispatcher) applyLevelUpsWithoutCirclet(w *world.World, s *world.Session, e *world.Entity) bool {
	return d.levelUps(w, s, e, false)
}

func (d *Dispatcher) levelUps(w *world.World, s *world.Session, e *world.Entity, circlet bool) bool {
	gained := int32(0) // levels actually crossed — the Chaos Point grant below is per level
	celestial := isCelestialTier(e.ClassMaster)
	levelCap := level.MaxLevelForTier(e.ClassMaster)
	for e.Level < levelCap && e.Exp >= level.NextLevelExpTier(e.Level, e.ClassMaster) {
		if archExpLocked(e) {
			break
		}
		// Celestial quest gates: the 40/90 caps stay locked until /destravar40 and
		// /destravar90 set the flags. At the gate CheckGetLevel returns 0 without
		// leveling (CMob.cpp:1107), so stop the loop here.
		if celestialLevelLocked(e) {
			break
		}
		e.Level++
		// The HP/MP increments belong to the BaseScore (CMob.cpp:1116) — writing
		// only the live MaxHP would be undone by the next refreshScore (= base +
		// equip).
		e.BaseMaxHP = addClamp(e.BaseMaxHP, level.IncHP(e.Class), level.MaxHPCap)
		e.BaseMaxMP = addClamp(e.BaseMaxMP, level.IncMP(e.Class), level.MaxMPCap)
		// +1 AC per level for every tier (CMob.cpp:1133,1145,1150). This keeps the
		// live value right for the rest of the session; playerBaseAC rebuilds the
		// same total from the (now higher) level on the next login.
		e.BaseAC++
		// SkillBonus +3/level (+4 from 200) and SpecialBonus +2/level are Mortal/Arch
		// grants only; Celestial tiers grant AC + attribute points and nothing else
		// (CMob.cpp:1121-1151).
		if !celestial {
			if e.Level >= 200 {
				e.SkillBonus += 4
			} else {
				e.SkillBonus += 3
			}
			e.SpecialBonus += 2
		}
		// The legacy levels once per CheckGetLevel and runs SetCircletSubGod
		// after each one, so check every level crossed, not only the last.
		if circlet {
			d.setCircletSubGod(w, s, e)
		}
		gained++
	}
	if gained == 0 {
		d.expQuarterBonus(w, s, e)
		return false
	}
	e.ExpSegment = 0
	// BASE_GetBonusScorePoint reads the equipment-free BaseScore attributes: it
	// derives "points already spent" as (attr − class base). The live e.Str/e.Int/…
	// are CurrentScore (base + equipment), so feeding them here over-counts the spend
	// by whatever the gear adds and drives the grant to 0 — the "no points on level-up"
	// bug for any character wearing attribute gear. Use the allocated BaseScore.
	e.ScoreBonus = scoreBonusFor(e)
	d.refreshScore(e) // fold the base HP/MP gains into the live score
	// Full heal on level-up to the EFFECTIVE maxima. The legacy writes
	// CurrentScore.MaxHp (CMob.cpp:1118), which there already includes the Buff
	// Loop and EF_HPADD; here those live outside e.MaxHP, so healing to the flat
	// value made the HP bar drop on every level-up for anyone with HP gear/buffs.
	e.HP, e.MP = effectiveMaxHP(e), effectiveMaxMP(e)
	if s != nil {
		// Raise the ReqHp/ReqMp ceilings to match, as SetReqHp/SetReqMp would.
		setReqHp(s, e)
		setReqMp(s, e)
	}

	// Visible level-up: a fresh score window (own attributes) + the etc packet that
	// carries the new ScoreBonus (free attribute points) — UpdateScore does NOT carry
	// it, so without SendEtc the client never shows the points gained. Plus the
	// level-up sparkle to the killer and everyone who can see it.
	motion := protocol.EncodeMotion(motionLevelUp, motionLevelUpParm)
	if s != nil {
		d.sendClientMessage(w, s, msgLevelUp)
		d.sendScore(w, s, e)
		d.sendEtc(w, s, e)
		w.Send(s, protocol.MsgMotion, motion)
	}
	w.BroadcastInView(e.ID, protocol.MsgMotion, motion)
	// DoItemLevel runs after the level-up text (SendFunc.cpp:1040-1043), once per
	// level crossed since the legacy levels once per check.
	for lvl := e.Level - gained + 1; lvl <= e.Level; lvl++ {
		d.doItemLevel(w, s, e, int(lvl))
	}

	// Chaos Points paid back for the levels just gained (issue #279). Last on
	// purpose: it can emit a CreateMob that recolors the nick, which must land
	// after the score/etc refresh above, not in the middle of it.
	d.grantLevelUpPKPoint(w, s, e, gained)
	// A Mortal climbs to the Perdão maximum step by step, reaching it at displayed
	// level 35, where it also gets the full scroll effect once.
	if e.ClassMaster == classMasterMortal {
		if e.Level-gained < perdaoMortalLevel && e.Level >= perdaoMortalLevel {
			d.applyPerdao(w, s, e)
		} else if e.Level < perdaoMortalLevel {
			d.rampMortalPKPoint(w, s, e)
		}
	}
	return true
}

// addClamp returns v+inc clamped to [0, limit], avoiding int32 overflow.
func addClamp(v, inc, limit int32) int32 {
	sum := int64(v) + int64(inc)
	if sum > int64(limit) {
		return limit
	}
	if sum < 0 {
		return 0
	}
	return int32(sum)
}

// Terra Mistica step 2 (MobKilled.cpp:2909-2921): after the loot rolls, a
// kill of a face-239/241 mob has a 1-in-20 chance to move the reward target's
// flag 1 -> 2. The legacy short-circuits the face test before rand(), so
// other mobs draw nothing; the roll happens whatever the flag is.
const (
	terraMisticaMissionFlag = 1
	terraMisticaFaceA       = 239
	terraMisticaFaceB       = 241
	terraMisticaKillOdds    = 20

	// mobFaceOffset is STRUCT_MOB.Equip[0].sIndex in the 816-byte template.
	mobFaceOffset = 140
)

// msgWatchingTownSuccess is Language.txt _NN_Watching_Town_Success (4), in Windows-1252.
const msgWatchingTownSuccess = "Quest: Voc\xea aprova a prote\xe7\xe3o da cidade."

// mobFace returns the mob's Equip[0].sIndex from its template. EquipVisual
// carries the refine overlay, so the raw template is the faithful source.
func mobFace(mob *world.Entity) int {
	if len(mob.Template) < mobFaceOffset+2 {
		return 0
	}
	return int(binary.LittleEndian.Uint16(mob.Template[mobFaceOffset:]))
}

func (d *Dispatcher) terraMisticaKill(w *world.World, ks *world.Session, reward, mob *world.Entity) {
	if !world.IsPlayer(reward.ID) {
		return
	}
	if face := mobFace(mob); face != terraMisticaFaceA && face != terraMisticaFaceB {
		return
	}
	if w.Rand().Intn(terraMisticaKillOdds) != 0 || reward.TerraMistica != terraMisticaMissionFlag {
		return
	}
	reward.TerraMistica = terraMisticaRewardFlag
	if ks == nil {
		return
	}
	d.sendClientMessage(w, ks, msgWatchingTownSuccess)
	// Persist off the loop, like amuMistico and exploitLeader.
	w.SaveCharacterThen(ks, func(*world.World, *world.Session) {})
	d.log.Info("terra mistica mission", "conn", ks.Conn, "name", reward.Name)
}

// sendExpPanel shows "+N de EXP" in the custom EXP panel (SendMsgExp).
func sendExpPanel(w *world.World, s *world.Session, applied int64) {
	sendPanelLine(w, s, fmt.Sprintf("+%d de EXP", applied), expPanelDefaultColor)
}

// sendPanelLine is SendMsgExp: one coloured line in the custom EXP panel.
func sendPanelLine(w *world.World, s *world.Session, text string, color uint32) {
	w.Send(s, protocol.MsgExpPanel, protocol.EncodeExpPanelBody(text, color))
}

// Language.txt 53-56, in the table's Windows-1252 bytes.
const (
	msgLevelUp = " + + + + SUBIU DE N\xcdVEL + + + + " // _NN_Level_Up (53)
)

var msgQuarterBonus = [4]string{"", "1/4 BONUS", "2/4 BONUS", "3/4 BONUS"} // _NN_1/2/3_Quarters_Bonus (56/55/54)

// expQuarterBonus is the non-level half of CMob::CheckGetLevel
// (CMob.cpp:1094-1180): crossing each quarter of the current level's EXP bar
// once refills HP/MP and shows "N/4 BONUS" with the level-up sparkle
// (SendFunc.cpp:1045-1057). Gated levels (Celestial 39/89, Arch Lindy) return
// before the check in the legacy too.
func (d *Dispatcher) expQuarterBonus(w *world.World, s *world.Session, e *world.Entity) {
	cm := e.ClassMaster
	if e.Level >= level.MaxLevelForTier(cm) || archExpLocked(e) {
		return
	}
	if celestialLevelLocked(e) {
		return
	}
	seg := expQuarter(e.Exp, e.Level, cm)
	if seg <= e.ExpSegment {
		return
	}
	e.ExpSegment = seg
	e.HP, e.MP = effectiveMaxHP(e), effectiveMaxMP(e)
	if s == nil {
		return
	}
	setReqHp(s, e)
	setReqMp(s, e)
	d.sendClientMessage(w, s, msgQuarterBonus[seg])
	d.sendScore(w, s, e)
	motion := protocol.EncodeMotion(motionLevelUp, motionLevelUpParm)
	w.Send(s, protocol.MsgMotion, motion)
	w.BroadcastInView(e.ID, protocol.MsgMotion, motion)
}

// expQuarter is the highest quarter (0..3) of the level bar exp has reached.
// The legacy picks the highest one first, so a big gain skips straight to it.
func expQuarter(exp int64, lvl int32, cm uint8) int8 {
	var cur int64
	if lvl > 0 {
		cur = level.NextLevelExpTier(lvl-1, cm)
	}
	delta := (level.NextLevelExpTier(lvl, cm) - cur) / 4
	for q := int8(3); q >= 1; q-- {
		if exp >= cur+delta*int64(q) {
			return q
		}
	}
	return 0
}
