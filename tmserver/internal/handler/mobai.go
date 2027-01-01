package handler

import (
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/combat"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/level"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/rng"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/route"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Mob-AI tuning (CMob.cpp; the orchestration loop that drove these per tick is not
// in the available source, so cadences/ranges are faithful-in-spirit, UNVERIFIED).
const (
	leashRadius      = 16   // HALFGRIDX: target outside the mob's home box drops aggro
	meleeRange       = 1    // reach floor when the template has no EF_RANGE gear
	kefraBossRange   = 25   // CMob.cpp BattleProcessor: KEFRA_BOSS ignores EF_RANGE
	mobAttackCadence = 1000 // ms between a mob's attacks (≈ the player 800ms guard)
	// wakeRadius gates the per-tick aggro scan: an idle mob with no player within
	// this Chebyshev distance skips FindEnemyFromView entirely. It is ViewRange
	// rather than the player-aggro window so visible guard-vs-mob encounters still
	// start when the watcher is near the edge of the scene.
	wakeRadius = world.ViewRange
	// roamRadius gates roaming the same way, but must exceed ViewRange (16) so a
	// player never watches a frozen patrol: mobs start walking just beyond what
	// the client can see. Same divergence class as wakeRadius.
	roamRadius = 20
)

// autoSaveTicks: the legacy saves one player every 8 half-second ticks
// (ProcessSecTimer, SecCounter%8).
const autoSaveTicks = 4

// Tick is the world's per-tick mob-AI hook (registered via World.SetTickHandler).
// It runs inside the loop goroutine, so it mutates entities directly. Each live
// monster acquires a nearby hostile player or mob as a target, then chases and
// melees it. Non-combat NPCs (shops/quest givers/town services) and dead mobs are
// skipped.
//
// UNVERIFIED / deferred (captura): real pathfinding (we step one Chebyshev
// tile), roaming/segments/summons, and the player death/resurrection flow (a
// player dropped to 0 HP just stops being a valid target).
func (d *Dispatcher) Tick(w *world.World) {
	// One bump per tick, up front: both regenPlayers (natural-regen phase) and
	// sweepAffects (per-player stagger) read this counter, and regenPlayers runs
	// first, so it cannot live inside either sweep.
	d.tickCount++
	if d.tickCount%autoSaveTicks == 0 {
		w.SaveNextPlayer()
	}
	events := !d.cfg.SecondaryChannel // state shared with channel 1 (presence.go)
	if events {
		d.resetGuildFameWeekly(w)
	}
	d.clearFailedLogins()
	if events {
		d.tickKefra(w)
	}
	d.tickNightmare(w)
	d.tickRuneQuest(w)
	d.tickRuneQuestRooms(w)
	d.ensureGuildStateLoaded(w)

	// Dormancy gate: snapshot the (few) in-play player positions once, so the
	// ~10k idle mobs far from any player skip the 81-cell aggro scan. The scratch
	// slices live on the Dispatcher (loop-only) to avoid a per-tick allocation.
	d.playersX, d.playersY = d.playersX[:0], d.playersY[:0]
	w.ForEachPlayer(func(_ *world.Session, e *world.Entity) {
		d.playersX = append(d.playersX, e.X)
		d.playersY = append(d.playersY, e.Y)
	})

	d.guardIDs = d.guardIDs[:0]
	w.ForEachMob(func(id int, e *world.Entity) {
		if e.MobsOnly && e.HP > 0 {
			d.guardIDs = append(d.guardIDs, id)
		}
	})

	w.ForEachMob(func(id int, e *world.Entity) {
		if e.HP > 0 && !runsMobAI(e) && patrolNPCs[e.Name] {
			if d.playerNear(e.X, e.Y, roamRadius) {
				d.mobRoam(w, id, e)
			}
			return
		}
		if !runsMobAI(e) || e.HP <= 0 {
			return // town/service NPCs don't fight; dead mobs do nothing
		}
		if e.Summoner != 0 {
			d.summonTick(w, id, e) // summoned pets follow their own AI (summon.go)
			return
		}
		if e.Target == 0 && hasEnemyList(e) {
			e.Mode = world.MobCombat
			d.mobBattle(w, id, e)
			return
		}
		if e.Target == 0 {
			if !d.playerNear(e.X, e.Y, roamRadius) {
				return // dormant: nobody close enough to see or be aggroed
			}
			// Aggro only while the mob is inside its own segment box — a returning
			// or wandering mob far from its anchor doesn't engage (StandingBy
			// CMob.cpp:162 checks the MOB's position against SegmentX±HALFGRIDX).
			// Followers never self-aggro (Leader != 0): StandingBy only calls
			// GetEnemyFromView for leaders (CMob.cpp:158); they join fights via
			// the group drag (setGroupBattle).
			if e.Leader == 0 && d.playerNear(e.X, e.Y, wakeRadius) &&
				chebyshev(e.X, e.Y, e.SegmentX, e.SegmentY) <= leashRadius {
				find := w.FindEnemyFromView
				if e.MobsOnly {
					find = w.FindMobEnemyFromView
				}
				if p := find(e.X, e.Y, e.Clan); p != 0 &&
					(!world.IsPlayer(p) || !inSafeCity(w, p)) {
					setGroupBattle(w, id, e, w.Entity(p))
				}
			}
			if e.Target == 0 {
				d.nightmareWaveHuntsGuard(w, id, e)
			}
			if e.Target == 0 {
				d.mobRoam(w, id, e)
				return
			}
		}
		if e.Target != 0 {
			d.mobBattle(w, id, e)
		}
	})
	d.tickQuestAreaReset(w)
	d.guardQuest256Areas(w)
	d.regenPlayers(w)
	d.sweepAffects(w)
	d.sweepMobAffects(w)
	d.sweepGuilty(w)
	d.sweepDuelInvites(w)
	d.sweepDuelArena(w)
	d.tickKingdomRvR(w)
	if events {
		d.tickTowerWar(w)
	}
	d.tickKingdomWar(w)
	if events {
		d.tickGuildWar(w)
	}
	if d.tickCount%minTimerTickPeriod == 0 {
		if events {
			d.reserveGuildMedal(w)
		}
		d.relockGates(w)
		d.tickBattleRoyale(w)
		d.tickColiseum(w)
		if events {
			d.tickCastleWar(w)
		}
	}
	d.tickRoyaleWalls(w)
	d.decayGroundItems(w)
	if events {
		d.tickCityTaxSave(w)
		d.tickCastle(w)
	}
	d.tickWater(w)
	d.tickCarta(w)
	d.tickLottery(w)
	d.respawnMobs(w)
	d.generateMobs(w)
	// World events (issue #116). tickWeather sits after generateMobs so this
	// reads in the legacy ProcessMinTimer order: generators first
	// (ProcessSecMinTimer.cpp:2720-2789), then the weather roll (:2791).
	d.tickWeather(w)
	d.pollNPCConfig(w) // hot-reload moderator NPC edits (npc-editing-plan.md)
	d.pollWorldEventConfig(w)
}

type questArea struct {
	x1, y1 int16
	x2, y2 int16
}

func (a questArea) contains(x, y int16) bool {
	return x > a.x1 && y > a.y1 && x < a.x2 && y < a.y2
}

// guardQuest256Areas ports the ProcessSecMinTimer QuestFlag guard for the five
// Quest 256 arenas. Entering without the matching volatile flag recalls the
// player, which is the behavior Mestre Grifo must satisfy before teleporting.
func (d *Dispatcher) guardQuest256Areas(w *world.World) {
	w.ForEachPlayer(func(s *world.Session, e *world.Entity) {
		if e.Level >= 1000 {
			return
		}
		for _, step := range quest256Steps {
			if step.area.contains(e.X, e.Y) && e.QuestFlag != step.flag {
				d.recall(w, s, e)
				return
			}
		}
	})
}

// battleDragBox is the SetBattle engage box: a group member joins the fight only
// when the target is within ±23 of it (Server.cpp:8029).
const battleDragBox = 23

// setGroupBattle puts a mob in combat with target and drags its group into the
// same fight — SetBattle (Server.cpp:8013-8047) plus the PartyList propagation
// of the AI tick (ProcessSecMinTimer.cpp:1882-1929): resolve the mob's leader
// (or itself), then every living member within the drag box records the target
// in its EnemyList. The leader itself is dragged too (the original block only
// walks PartyList — leaders join via their own paths; folding it here is a
// small, coherent divergence).
func setGroupBattle(w *world.World, id int, e, target *world.Entity) {
	if target == nil {
		return
	}
	setBattle(w, id, e, target)
	lid := e.Leader
	if lid == 0 {
		lid = id
	}
	le := w.Entity(lid)
	if le == nil {
		return
	}
	drag := func(mid int, me *world.Entity) {
		if mid == id || me == nil || me.HP <= 0 || !runsMobAI(me) {
			return
		}
		if abs16(me.X-target.X) <= battleDragBox && abs16(me.Y-target.Y) <= battleDragBox {
			setBattle(w, mid, me, target)
		}
	}
	if lid != id {
		drag(lid, le)
	}
	for _, m := range le.PartyList {
		if m < world.MaxUser {
			continue // empty slot (0) or a player id — mob groups only
		}
		drag(m, w.Entity(m))
	}
}

func runsMobAI(e *world.Entity) bool {
	if e == nil {
		return false
	}
	// City guards are protected from player damage like other town NPCs, but they
	// still police hostile mobs in town (guard-vs-mob parity).
	return !e.NonCombatNPC || e.Clan == 7 || e.Clan == 8
}

const (
	nightmareHuntRadius  = 16 // tiles within which a wave monster goes for the NPCs
	nightmareGuardHitMin = 50 // a wave monster's hit takes 50..500 HP from an NPC
	nightmareGuardHitMax = 500
)

// nightmareWaveHuntsGuard sends a Nightmare wave monster that has no target after
// the closest living NPC to protect, so the NPCs actually get worn down.
func (d *Dispatcher) nightmareWaveHuntsGuard(w *world.World, id int, e *world.Entity) {
	if world.NightmareGenerator(int(e.GenIndex)) < 0 {
		return
	}
	best, bestDist := 0, nightmareHuntRadius+1
	for _, gid := range d.guardIDs {
		if g := w.Entity(gid); g != nil && g.HP > 0 {
			if dist := chebyshev(e.X, e.Y, g.X, g.Y); dist < bestDist {
				best, bestDist = gid, dist
			}
		}
	}
	if best != 0 {
		setGroupBattle(w, id, e, w.Entity(best))
	}
}

// isVine reports the Muro de Espinhos wall (createVine): a generator-less route-3
// mob. It is a plain obstacle that enemies may hit but that never fights back.
func isVine(e *world.Entity) bool {
	return e.RouteType == 3 && e.GenIndex < 0 && e.Summoner == 0
}

func setBattle(w *world.World, id int, e, target *world.Entity) {
	if e == nil || target == nil || id <= 0 || target.ID <= 0 || id >= world.MaxMob || target.ID >= world.MaxMob || id == target.ID {
		return
	}
	if isVine(e) {
		return // the wall never retaliates (user request, 06/12)
	}
	targetInWorld := w.Entity(target.ID) != nil
	if e.Mode == world.MobEmpty || (targetInWorld && target.Mode == world.MobEmpty) {
		return
	}
	if world.IsPlayer(target.ID) {
		if sameKingdom(e.Clan, target.Clan) {
			return
		}
		if targetInWorld {
			if m, ok := w.SessionMode(target.ID); !ok || m != world.UserPlay {
				return
			}
		}
	}
	if abs16(e.X-target.X) > battleDragBox || abs16(e.Y-target.Y) > battleDragBox {
		return
	}
	e.Mode = world.MobCombat
	addEnemyList(e, target)
	sendFightAction(w, id, e)
	if targetInWorld {
		selectTargetFromEnemyList(w, e)
	} else if e.Target == 0 {
		// Several low-level tests pass a synthetic attacker entity rather than a
		// world-owned player. Production targets are always in World and use the
		// EnemyList selection above.
		e.Target = target.ID
	}
}

func sendFightAction(w *world.World, id int, e *world.Entity) {
	if e == nil {
		return
	}
	say := w.Rand().Intn(4) // Server.cpp SetBattle consumes rand()%4 on engage.
	gen := w.GeneratorAt(int(e.GenIndex))
	if gen == nil || e.Leader != 0 || gen.FightAction[say] == "" {
		return
	}
	sendMobChat(w, id, gen.FightAction[say])
}

// sendMobChat ports SendSay (SendFunc.cpp:1779-1792).
func sendMobChat(w *world.World, id int, text string) {
	if text == "" {
		return
	}
	payload := protocol.EncodeMessageChatBody(text)
	w.ForEachInView(id, func(vs *world.Session, _ *world.Entity) {
		w.SendTo(vs, protocol.Header{Type: protocol.MsgMessageChat, ID: uint16(id)}, payload)
	})
}

// addEnemyList ports AddEnemyList (CMob.cpp:330-387).
func addEnemyList(e, target *world.Entity) {
	if e == nil || target == nil || target.ID <= 0 || target.ID >= world.MaxMob {
		return
	}
	if world.IsPlayer(target.ID) {
		if target.Rsv&world.RsvHide != 0 || target.Merchant&1 != 0 {
			return
		}
	}
	for _, id := range e.EnemyList {
		if id == target.ID {
			return
		}
	}
	for i, id := range e.EnemyList {
		if id == 0 {
			e.EnemyList[i] = target.ID
			return
		}
	}
}

// removeEnemyList ports RemoveEnemyList (CMob.cpp:389-403).
func removeEnemyList(e *world.Entity, targetID int) {
	if e == nil || targetID <= 0 {
		return
	}
	for i, id := range e.EnemyList {
		if id == targetID {
			e.EnemyList[i] = 0
			return
		}
	}
}

func clearEnemyList(e *world.Entity) {
	if e != nil {
		e.EnemyList = [protocol.MaxTarget]int{}
	}
}

func hasEnemyList(e *world.Entity) bool {
	if e == nil {
		return false
	}
	for _, id := range e.EnemyList {
		if id != 0 {
			return true
		}
	}
	return false
}

// selectTargetFromEnemyList ports SelectTargetFromEnemyList (CMob.cpp:405-492).
func selectTargetFromEnemyList(w *world.World, e *world.Entity) {
	if e == nil {
		return
	}
	e.Target = 0
	enemyDist := [protocol.MaxTarget]int{}
	for i := range enemyDist {
		enemyDist[i] = world.MaxUser
	}
	dis := enemySelectRange(e)
	for i, enemyID := range e.EnemyList {
		if enemyID <= 0 || enemyID >= world.MaxMob {
			continue
		}
		enemy := w.Entity(enemyID)
		if enemy == nil || enemy.Mode == world.MobEmpty || enemy.HP <= 0 {
			e.EnemyList[i] = 0
			continue
		}
		if world.IsPlayer(enemyID) {
			if sameKingdom(e.Clan, enemy.Clan) {
				e.EnemyList[i] = 0
				continue
			}
			if enemy.Rsv&world.RsvHide != 0 {
				e.EnemyList[i] = 0
				continue
			}
			if enemy.Level > level.MaxLevel && enemy.Merchant&1 == 0 {
				e.EnemyList[i] = 0
				continue
			}
		}
		if enemy.X < e.X-int16(dis) || enemy.X > e.X+int16(dis) ||
			enemy.Y < e.Y-int16(dis) || enemy.Y > e.Y+int16(dis) {
			e.EnemyList[i] = 0
			continue
		}
		enemyDist[i] = mobDistance(e.X, e.Y, enemy.X, enemy.Y)
		if enemyID > world.MaxUser {
			enemyDist[i] += 2 // CMob.cpp uses > MAX_USER, so id==MAX_USER is unpenalized.
		}
	}
	bestDist := world.MaxUser
	best := 0
	for i, enemyID := range e.EnemyList {
		if enemyID != 0 && bestDist >= enemyDist[i] {
			best = enemyID
			bestDist = enemyDist[i]
		}
	}
	if bestDist != world.MaxUser {
		e.Target = best
	}
}

func enemySelectRange(e *world.Entity) int {
	dis := 6
	if e.Clan == summonClan || e.Clan == 7 || e.Clan == 8 {
		dis = 12
	}
	if int(e.X)/128 < 12 && int(e.Y)/128 > 25 {
		dis = 8
	}
	if isKefraBoss(e) {
		dis = leashRadius
	}
	return dis
}

// generateMobs is the per-generator regeneration timer (the GenerateMobs block
// of ProcessSecMinTimer.cpp:2720-2760): once per minute (60 ticks at the 1s
// cadence), every block whose MinuteGenerate is positive fires on its phase —
// `minute % MinuteGenerate == idx % MinuteGenerate` — topping its population
// back up in whole groups. Not ported: the hardcoded skip of blocks
// {0,1,2,5,6,7} (a Coliseum event hack).
func (d *Dispatcher) generateMobs(w *world.World) {
	if d.tickCount%60 != 0 {
		return
	}
	minute := d.tickCount / 60
	for idx := 0; idx < w.GeneratorCount(); idx++ {
		g := w.GeneratorAt(idx)
		if g == nil || g.MinuteGenerate <= 0 || world.IsWaterGenerator(idx) || world.IsKefraGenerator(idx) || world.NightmareGenerator(idx) >= 0 {
			continue
		}
		if minute%g.MinuteGenerate != idx%g.MinuteGenerate {
			continue
		}
		d.revealSpawned(w, w.GenerateMob(idx))
		d.rerollMinuteGenerate(w, g)
	}
}

// dungeonPos and dungeonItem are DungeonPos/DungeonItem (Basedef.cpp:587-623).
var dungeonPos = [30][2]int16{
	{244, 3822}, {380, 3810}, {352, 3780}, {349, 3748}, {456, 3736}, {562, 3802},
	{592, 3770}, {612, 3795}, {748, 3732}, {740, 3776}, {424, 3892}, {478, 3928},
	{432, 3944}, {402, 3876}, {492, 4076}, {448, 4078}, {996, 3988}, {922, 4062},
	{802, 4000}, {774, 4048}, {710, 3988}, {660, 4076}, {788, 3860}, {876, 3892},
	{964, 3821}, {956, 3732}, {1032, 3820}, {1104, 3737}, {1124, 3804}, {1132, 3756},
}
var dungeonItem = [10]int16{421, 422, 423, 419, 420, 685, 691, 696, 696, 696}

// rerollMinuteGenerate re-draws a long-period block's interval after it fires
// (ProcessSecMinTimer.cpp:2737-2785). Blocks at 3800+ also scatter 5-9 prize
// items on a random DungeonPos cell while the dungeon event is on.
func (d *Dispatcher) rerollMinuteGenerate(w *world.World, g *world.Generator) {
	r := w.Rand()
	switch m := g.MinuteGenerate; {
	case m >= 3800:
		g.MinuteGenerate = r.Intn(1000) + 3800
		if d.noDungeonEvent {
			return
		}
		pos := dungeonPos[r.Intn(30)]
		for n := r.Intn(5) + 5; n > 0; n-- {
			it := world.Item{Index: dungeonItem[r.Intn(10)]}
			refine.ItemBonus(&it, 0, false, 0, d.bonusItem(it.Index), r.Rand)
			d.dropToGround(w, it, pos[0], pos[1], int16(r.Intn(4)))
		}
	case m >= 2000:
		g.MinuteGenerate = r.Intn(1800) + 2000
	case m >= 1000:
		g.MinuteGenerate = r.Intn(1000) + 1000
	case m >= 500:
		g.MinuteGenerate = r.Intn(500) + 500
	}
}

// playerNear reports whether any snapshotted player is within radius (Chebyshev)
// of (x,y) — the cheap pre-check before the real aggro scan / roaming work.
func (d *Dispatcher) playerNear(x, y int16, radius int) bool {
	for i := range d.playersX {
		if abs16(x-d.playersX[i]) <= radius && abs16(y-d.playersY[i]) <= radius {
			return true
		}
	}
	return false
}

// respawnMobs re-spawns monsters whose post-death delay has elapsed and reveals
// each one to the players already in view.
func (d *Dispatcher) respawnMobs(w *world.World) {
	d.revealSpawned(w, w.SpawnDueRespawns(w.Now()))
}

// revealSpawned announces freshly spawned mobs to the players already in view,
// so a respawn/regeneration is seen immediately rather than only when a player
// next walks (revealMobsInView). MarkSeen guards against a duplicate CreateMob
// if that walk-reveal also fires this tick.
func (d *Dispatcher) revealSpawned(w *world.World, ids []int) {
	for _, id := range ids {
		mob := w.Entity(id)
		if mob == nil {
			continue
		}
		body := protocol.EncodeCreateMobBody(d.createMobFrom(mob, 0))
		w.ForEachInView(id, func(vs *world.Session, _ *world.Entity) {
			if w.MarkSeen(vs, id) {
				w.SendTo(vs, protocol.Header{Type: protocol.MsgCreateMob, ID: protocol.IDScene}, body)
			}
		})
	}
}

// inSafeCity reports whether player conn is standing inside a city rectangle —
// a safe zone where mobs neither aggro nor attack (so a respawned player can
// recover). Mirrors the original town no-combat behaviour (BASE_GetVillage).
func inSafeCity(w *world.World, conn int) bool {
	e := w.Entity(conn)
	return e != nil && world.Village(e.X, e.Y) >= 0
}

// naturalRegenTicks is the passive-regen cadence: the legacy trickle runs on
// SecCounter%20 of a 500ms timer (ProcessSecMinTimer.cpp:780) = every 10s. Our
// tick is 1s, so every 10th tick.
const naturalRegenTicks = 10

// regenPlayers is the HP/MP upkeep pass (ProcessSecMinTimer.cpp:760-799). It runs
// on the 1s world tick, which matches the legacy drain cadence (SecCounter%2 of a
// 500ms timer) exactly.
//
// The model is request-based, and it is the SAME model potions use: nothing writes
// the live bar directly. Callers raise the ReqHp/ReqMp target; applyHp/applyMp
// close the gap by at most applyCasting per tick. A player with no healing debt
// (ReqHp <= HP) costs nothing — applyHp reports no movement and we send no packet.
//
// The dead (HP==0) don't regen — they must _MSG_Restart first.
//
// Gear EF_REGENHP/EF_REGENMP are NOT added: the legacy Celestial branch that did
// (ProcessSecMinTimer.cpp:676-680) sits in a commented-out block (646-758).
func (d *Dispatcher) regenPlayers(w *world.World) {
	now := time.Now().Unix()
	w.ForEachPlayer(func(s *world.Session, e *world.Entity) {
		if d.tickCount%timedItemPeriod == 0 { // dead players' gear runs out too
			d.tickTimedEquip(w, s, e, time.Unix(now, 0))
		}
		if e.HP <= 0 {
			return
		}
		d.expireWandererBags(w, s, e, now)
		if d.tickCount%regenMobTicks == 0 {
			d.chargeAltar(w, s, e)
		}
		// Expire the Divine buff when its wall-clock deadline passes (captura §B): drop
		// the affect and push the (now lower) score + buff snapshot.
		if e.DivineEnd > 0 && now >= e.DivineEnd && e.HasAffect(world.AffectDivine) {
			e.ClearAffect(world.AffectDivine)
			e.DivineEnd = 0
			d.refreshScore(e)
			d.sendScore(w, s, e)
			d.sendAffect(w, s, e)
		}
		d.tickHourlyRegen(w, s, e)
		if d.tickCount%naturalRegenTicks == 0 {
			s.ReqHp += e.Level + 30
			s.ReqMp += e.Level + 30
		}
		// Both bars always drain; only the SEND is either/or. Keep these as separate
		// statements — folding them into `if applyHp(...) else if applyMp(...)` would
		// short-circuit and stop MP regenerating whenever HP is.
		movedHP := applyHp(s, e)
		movedMP := applyMp(s, e)
		// SendScore (multicast) when HP moved, else SendSetHpMp (self-only) for a
		// mana-only change — the original's exact else-if, so an MP tick never costs
		// a 152B broadcast. UpdateScore already carries Mp, so the HP branch covers both.
		if movedHP {
			d.sendScore(w, s, e)
		} else if movedMP {
			d.sendSetHpMp(w, s, e)
		}
	})
}

// hourlyRegenTicks is RegenMob's Unk_2736%450 gate (Server.cpp:4870-4872):
// 450 calls x 8 s = 1 h of the character's own alive time since login.
const hourlyRegenTicks = 3600

// tickHourlyRegen advances e's alive-time counter by one 1s tick and runs the
// legacy hourly block in its order: PKPoint recovery, egg incubation, mount
// hunger (Server.cpp:4874-4924).
func (d *Dispatcher) tickHourlyRegen(w *world.World, s *world.Session, e *world.Entity) {
	e.AliveTicks++
	if e.AliveTicks%hourlyRegenTicks != 0 {
		return
	}
	d.recoverPKPoint(w, s, e)
	d.tickIncubation(w, s, e)
	d.tickMountFeed(w, s, e)
}

// tickIncubation counts an equipped egg's incubation cooldown down by one
// (RegenMob, Server.cpp:4884-4894). Only an EQUIPPED egg ticks — that is the
// mechanic: a failed refine stamps the cooldown and the player has to wear the
// egg and wait it out before trying again. Without this the refine path's
// _NN_Incu_Wait_More gate would brick an egg permanently.
func (d *Dispatcher) tickIncubation(w *world.World, s *world.Session, e *world.Entity) {
	egg := &e.Equip[mountEquipSlot]
	if !isEgg(*egg) {
		return
	}
	delay := itemInstanceAbility(*egg, efIncuDelay)
	if delay <= 0 {
		return
	}
	egg.Effects[2].Value = uint8(delay - 1)
	d.sendSlot(w, s, world.ItemPlaceEquip, mountEquipSlot, *egg)
	d.notify(w, s, NoticeIncuProceed)
}

// Battle decision codes — the BattleProcessor return values (CMob.cpp:233-328),
// consumed by the original AI tick at ProcessSecMinTimer.cpp:2089-2477. Only the
// three reach outcomes are modeled; 0x2 (teleport), 0x10 (return home) and 0x20
// (delete) belong to deferred systems.
const (
	battleChase   = 0x1    // out of reach → move toward the target
	battleRetreat = 0x100  // ranged mob with the target at close reach → back away
	battleAttack  = 0x1000 // in reach → strike
)

// mobBattle advances one engaged monster: validate the target, roll the Int
// hesitation, then attack / back away / chase per the BattleProcessor decision.
func (d *Dispatcher) mobBattle(w *world.World, id int, e *world.Entity) {
	selectTargetFromEnemyList(w, e)
	target := w.Entity(e.Target)
	if !validTarget(w, e, target) {
		removeEnemyList(e, e.Target)
		e.Target = 0
		e.Mode = world.MobIdle
		return
	}

	// Int-based hesitation (BattleProcessor CMob.cpp:279-284): a low-Int mob skips
	// this tick more often, which also naturally throttles its attacks. The
	// original rolls against BaseScore.Int; our mob Int is the template's
	// CurrentScore (the distinction for mobs is UNVERIFIED — templates ship both
	// equal).
	if int(e.Int) < w.Rand().Intn(100) {
		return
	}

	reach := mobReach(e)
	dis := mobDistance(e.X, e.Y, target.X, target.Y)
	switch battleCode(w.Rand(), dis, reach, int(e.Dex)) {
	case battleAttack:
		d.mobAttack(w, id, e, target)
	case battleRetreat:
		if isKefraBoss(e) {
			return
		}
		d.mobRetreat(w, id, e, target)
	default:
		if isKefraBoss(e) {
			return
		}
		d.mobStep(w, id, e, target)
	}
}

func mobReach(e *world.Entity) int {
	if isKefraBoss(e) {
		return kefraBossRange
	}
	reach := int(e.Range)
	if reach < meleeRange {
		return meleeRange // no EF_RANGE on the template's gear → melee adjacency
	}
	return reach
}

func isKefraBoss(e *world.Entity) bool {
	return e != nil && int(e.GenIndex) == world.KefraBossGenIndex
}

// battleCode ports the BattleProcessor reach decision (CMob.cpp:308-327): within
// reach it attacks, EXCEPT a ranged mob (Range>=4) whose target closed to <=4
// rolls against its Dex to back away and keep distance. The roll is consumed
// unconditionally inside the in-reach branch (CMob.cpp:310) — rand-call order is
// parity-relevant. Out of reach it chases. (The BASE_GetHitPosition adjustment is
// commented out in the source, so in-reach otherwise always attacks.)
func battleCode(r *rng.MSVC, dis, reach, dex int) int {
	if dis <= reach {
		roll := r.Intn(100)
		if reach >= 4 && dis <= 4 && roll > dex {
			return battleRetreat
		}
		return battleAttack
	}
	return battleChase
}

// validTarget reports whether a mob's target is still attackable: an in-play
// player or a hostile mob within the mob's leash box — centred on its current
// waypoint anchor (BattleProcessor leashes on SegmentX±HALFGRIDX, CMob.cpp:292;
// for a routeless mob the anchor is its spawn point).
//
// Summons keep their separate rules: pets attack monsters but never players or
// other pets, while regular mobs can still retaliate against pets. The summon
// side skips the waypoint leash — its leash is the distance to its OWNER,
// enforced by summonTick before mobBattle runs.
func validTarget(w *world.World, e, target *world.Entity) bool {
	if target == nil || target.HP <= 0 {
		return false
	}
	if !world.IsPlayer(target.ID) {
		if target.NonCombatNPC || target.Mode == world.MobEmpty {
			return false
		}
		if e.Summoner != 0 {
			return target.Clan != summonClan // pets fight monsters, never other pets
		}
		if chebyshev(e.SegmentX, e.SegmentY, target.X, target.Y) > leashRadius {
			return false
		}
		if target.Summoner != 0 {
			return true // regular mobs can retaliate against pets
		}
		if target.MobsOnly {
			// Nightmare waves exist to wear the NPCs down (user request, 06/12); the
			// clan matrix is bypassed and the leash is the distance to the NPC.
			return world.NightmareGenerator(int(e.GenIndex)) >= 0 && chebyshev(e.X, e.Y, target.X, target.Y) <= nightmareHuntRadius
		}
		return world.ClanHostile(e.Clan, target.Clan)
	}
	if e.Summoner != 0 || e.MobsOnly {
		return false // pets and Nightmare guards never attack players (clan 4 is friendly, clan.go)
	}
	if sameKingdom(e.Clan, target.Clan) {
		return false
	}
	if m, ok := w.SessionMode(target.ID); !ok || m != world.UserPlay {
		return false
	}
	if world.Village(target.X, target.Y) >= 0 {
		return false // target stepped into a safe city — break off (no chasing into town)
	}
	if isKefraGuard(e) {
		return inKefraHall(target.X, target.Y, kefraGuardLeash)
	}
	return chebyshev(e.SegmentX, e.SegmentY, target.X, target.Y) <= leashRadius
}

// mobAttack resolves a strike (melee or in-reach ranged — the original uses the
// same attack message for both, no projectile) against the target entity and
// broadcasts it so nearby players see the damage. Damage is server-authoritative
// via the shared combat formula. Player HP bars update from the Dam entry.
func (d *Dispatcher) mobAttack(w *world.World, id int, e, target *world.Entity) {
	// Recheck at the HP-mutation boundary in case a target was retained or
	// inserted through another battle path. Do this before cadence and RNG so a
	// rejected allied strike changes neither AtkTick nor the parity stream.
	if target == nil || world.IsPlayer(target.ID) && sameKingdom(e.Clan, target.Clan) {
		if target != nil {
			dropCurrentTarget(e, target.ID)
		}
		return
	}
	now := w.Now()
	if now < e.AtkTick+mobAttackCadence {
		return
	}
	e.AtkTick = now

	motion, skillIndex, resist := d.mobAttackSkill(w, e, target)
	if skillIndex >= kefraSkillRay && skillIndex <= kefraSkillThorns {
		d.mobAreaAttack(w, id, e) // ProcessSecMinTimer.cpp:2183 goto KefraAttackLabel
		return
	}
	// GetAttack (GetFunc.cpp:1631-1645): BASE_GetDamage with the target's plain AC
	// and combat 0 — no PvP AC×3, no mastery, no criticals — then reflect.
	dmg := combat.Damage(w.Rand(), int(e.Damage)+int(d.weaponDamage(e)), int(target.AC), 0)
	if resist >= 0 && resist <= 3 {
		dmg = (200 - int(effectiveResist(target, resist))) * dmg / 100 // GetFunc.cpp:1637
	}
	if target.MobsOnly && !e.MobsOnly {
		// Wave monsters wear the NPCs down with a flat random hit (user request, 06/12).
		dmg = nightmareGuardHitMin + w.Rand().Intn(nightmareGuardHitMax-nightmareGuardHitMin+1)
	}
	if world.IsPlayer(target.ID) {
		if target.ReflectDamage > 0 {
			dmg -= int(target.ReflectDamage)
			if dmg <= 0 {
				dmg = 1
			}
		}
		// The player's dodge roll (ProcessSecMinTimer.cpp:2209-2232).
		if miss := combat.ResolveParry(w.Rand(), -1, mobSkillParry(d.parryRate(e, target), skillIndex), target.Rsv&world.RsvBlock != 0); miss != 0 {
			dmg = miss
		}
	}
	if dmg > 0 {
		d.grantSummonHitExp(w, e, target, dmg) // before the HP drop caps the share
		var mountLoss int
		dmg, mountLoss = mountAbsorb(target, dmg)
		ts := w.Session(target.ID)
		if world.IsPlayer(target.ID) {
			dmg = d.mobManaControl(w, ts, target, dmg)
		}
		target.HP -= mobHitHpLoss(target, dmg)
		if target.HP < 0 {
			target.HP = 0
		}
		// Drop the victim's heal target by the damage, or regenPlayers heals it
		// straight back next tick (ProcessSecMinTimer.cpp:2389-2397).
		damageReqHp(ts, target, int32(dmg))
		d.linkMountHP(w, target) // ProcessSecMinTimer.cpp:2381
		if mountLoss > 0 {
			d.processAdultMount(w, ts, target, mountLoss) // ProcessSecMinTimer.cpp:2385
		}
	}
	// Diagnostic for the "one mob hit empties the HP bar" report (29/11).
	if world.IsPlayer(target.ID) && (target.HP == 0 || int32(dmg) > effectiveMaxHP(target)/4) {
		d.log.Info("mob big hit", "mob", e.Name, "mob_id", id, "mob_dmg", e.Damage, "weapon", d.weaponDamage(e),
			"target", target.Name, "target_ac", target.AC, "dmg", dmg, "hp_left", target.HP, "x", target.X, "y", target.Y)
	}

	body := protocol.MsgAttackBody{
		// -1 = leave the receiver's HP/MP alone (GetFunc.cpp GetAttack).
		CurrentHp:  -1,
		CurrentMp:  -1,
		ReqMp:      -1,
		PosX:       uint16(e.X),
		PosY:       uint16(e.Y),
		TargetX:    uint16(target.X),
		TargetY:    uint16(target.Y),
		AttackerID: uint16(id),
		Motion:     motion,
		SkillIndex: skillIndex,
		Dam:        []protocol.DamEntry{{TargetID: int32(target.ID), Damage: int32(dmg)}},
	}
	// HEADER.ID = ESCENE_FIELD, as the original mob attack (GetFunc.cpp GetAttack sets
	// sm->ID = ESCENE_FIELD). The client applies Dam[] to targets regardless of header,
	// but only registers the VICTIM's own HP→0 / death state from a field/scene event;
	// with HEADER.ID = the mob the dead player wasn't put into the death state and kept
	// acting (attacking, auto-potting). The target is in-view, so it receives this.
	payload := body.Encode()
	w.ForEachInView(id, func(vs *world.Session, _ *world.Entity) {
		w.SendTo(vs, protocol.Header{Type: protocol.MsgAttack, ID: protocol.IDScene}, payload)
	})

	// Mob targets: a pet's kill rewards its OWNER (MobKilled.cpp:181-190 credits
	// the Summoner); a monster that downs a pet removes it for good (removeType
	// 1; the Summoner guard in DespawnMob keeps it out of the respawn queue). Any
	// struck-but-alive monster records the attacker in its EnemyList.
	if !world.IsPlayer(target.ID) {
		if target.HP == 0 {
			if e.Summoner != 0 {
				d.mobKilled(w, e, target)
			} else {
				sendDieAction(w, target)
				w.DespawnMob(target.ID, 1)
				d.kefraMobKilled(w, target, e)
				d.nightmareMobKilled(w, target)
			}
			dropCurrentTarget(e, target.ID)
		} else {
			setGroupBattle(w, target.ID, target, e)
		}
		return
	}

	d.mobHitPlayerAfter(w, id, e, target)
}

// mobHitPlayerAfter is the post-hit tail shared by the single and area mob attacks:
// the victim's pets defend it, and a downed victim gets the death flow.
func (d *Dispatcher) mobHitPlayerAfter(w *world.World, id int, e, target *world.Entity) {
	// The victim's own pets defend it (summon.go).
	d.commandSummons(w, target.ID, e)

	// Player down: stop targeting it, unless an item cancels the death.
	if target.HP == 0 {
		victimSession := w.Session(target.ID)
		if victimSession != nil && d.deathSave(w, victimSession, target) {
			return
		}
		// MobKilled.cpp:3129: the death MSG_CNFMobKill puts the victim's client
		// in the death state and opens the return-to-city dialog right away.
		sendMobKill(w, target, id)
		if victimSession != nil {
			loss := mobDeathExpLoss(target.Level, target.ClassMaster, target.PKPoint)
			if loss > target.Exp {
				loss = target.Exp
			}
			if loss > 0 {
				d.bankDeathExp(target, loss)
				d.sendEtc(w, victimSession, target)
			}
			d.sendDeathExpNotice(w, victimSession, target, loss)
		}
		d.wearAttackFairy(w, victimSession, target)
		dropCurrentTarget(e, target.ID)
	}
}

func dropCurrentTarget(e *world.Entity, targetID int) {
	removeEnemyList(e, targetID)
	e.Target = 0
	if hasEnemyList(e) {
		e.Mode = world.MobCombat
	} else {
		e.Mode = world.MobIdle
	}
}

// mobRoam is the out-of-combat step — the non-summon branch of
// StandingByProcessor (CMob.cpp:156-229). A mob with a route walks its
// waypoints (pausing SegWait at each, then SetSegment picks the next); a mob
// without one walks back to its anchor if combat displaced it (the original's
// MOB_RETURN, BattleProcessor code 16). Summons (RouteType 5) never reach
// here — the Tick routes them to summonTick (summon.go).
func (d *Dispatcher) mobRoam(w *world.World, id int, e *world.Entity) {
	if isKefraBoss(e) {
		return
	}
	// GetNextPos only blocks the step (CMob.cpp:1191-1204): route waits and the
	// route-3 despawn (vine) still run.
	canWalk := !fixedFace(e) && !speedZero(e)
	from := e.SegProgress
	if e.RouteType == 0 || e.RouteType == 5 || !hasWaypoints(e) {
		if canWalk && (e.X != e.SegmentX || e.Y != e.SegmentY) {
			d.stepToward(w, id, e, e.SegmentX, e.SegmentY) // return home
		}
		return
	}
	if e.X == e.SegmentX && e.Y == e.SegmentY { // arrived at the current waypoint
		if e.RouteType == 3 && e.SegProgress == 4 {
			if e.WaitTicks > 0 {
				e.WaitTicks--
				return
			}
			runeQuestRouteEnd(w, e)
			w.RemoveGeneratorMob(id, 3) // StandingByProcessor 0x10000 → DeleteMob(index, 3)
			return
		}
		if e.RouteType == 6 {
			return // fixed guard post: SetSegment always resets to 0 (CMob.cpp:167)
		}
		if e.WaitTicks > 0 {
			// Pause countdown (legacy WaitSec -= 6 per AI cycle, CMob.cpp:192; our
			// tick is 1s so 1 tick ≈ 1s of SegWait — exact legacy cadence UNVERIFIED).
			e.WaitTicks--
			if e.WaitTicks > 0 {
				return
			}
		} else if wait := e.SegWait[e.SegProgress]; wait > 0 {
			e.WaitTicks = wait // arm the pause (CMob.cpp:183-188), advance when it runs out
			return
		}
		if setSegment(e) != 0 {
			return // route ended (RouteType 0/3): the mob became stationary
		}
	}
	if canWalk && d.stepToward(w, id, e, e.SegmentX, e.SegmentY) {
		// The line belongs to the segment just left (ProcessSecMinTimer.cpp:1950-1955).
		if gen := w.GeneratorAt(int(e.GenIndex)); gen != nil && e.SegProgress != from && from >= 0 && from < 4 {
			sendMobChat(w, id, gen.SegmentAction[from])
		}
	} else {
		// Couldn't move toward the waypoint (blocked/stuck): skip to the next one,
		// as the original does when GetNextPos can't advance (CMob.cpp:221-227).
		setSegment(e)
	}
}

// hasWaypoints reports whether the mob's instance route has any usable waypoint
// (0 marks an unused slot — the walker skips them, CMob.cpp:608).
func hasWaypoints(e *world.Entity) bool {
	for i := range e.SegListX {
		if e.SegListX[i] != 0 {
			return true
		}
	}
	return false
}

// setSegment ports CMob::SetSegment (CMob.cpp:494-620): advance SegProgress in
// the current direction, handle the ends per RouteType, skip zero waypoints, and
// anchor SegmentX/Y on the chosen one. Returns 0 when a new waypoint was picked;
// nonzero when the route ended and the mob went stationary.
//
// Per-RouteType end behaviour (both ends: past-4 while forward, past-0 while
// backward): 1 = restart at 0; 2 = ping-pong (also restarts forward at the home
// end); 3 would ping-pong here, but StandingByProcessor deletes it at waypoint 4
// before calling SetSegment again; 4 = circular loop; 6 = always reset to 0.
// RouteType 0 walks the list once and then becomes a fixed NPC — the original
// also flips Mode=4 and bit-packs the facing direction into MOB.Merchant
// (CMob.cpp:558-579); we only stop the walk (our Merchant carries the spawn-city
// bits and a nonzero value would disable the monster's AI) and re-anchor at the
// final waypoint. The original's RouteType 1/3 end paths read past the array
// (SegmentListX[5]/[-1], a decompile artifact) — clamped here.
func setSegment(e *world.Entity) int {
	if e.RouteType == 6 {
		e.SegProgress, e.SegDir = 0, 0
		e.SegmentX, e.SegmentY = e.SegListX[0], e.SegListY[0]
		e.WaitTicks = 0
		return 0
	}
	ret := 0
	// Bounded by twice the list length: every branch either lands on a valid
	// waypoint or resets/reverses at an end; 12 iterations exhaust all states
	// (guards against an all-zero list looping forever — hasWaypoints prevents
	// that upstream, this is belt-and-braces).
	for iter := 0; iter < 12; iter++ {
		if e.SegDir == 0 {
			e.SegProgress++
		} else {
			e.SegProgress--
		}
		if e.SegProgress < 0 { // walked backwards past home
			switch e.RouteType {
			case 1, 2: // restart forward from home (CMob.cpp:532-541)
				e.SegProgress, e.SegDir = 0, 0
				continue
			case 3: // one round trip done: stop at home (CMob.cpp:542-546, clamped)
				e.SegProgress = 0
				ret = 2
			default: // RouteType 0 shouldn't get here (CMob.cpp:523-530)
				e.SegProgress, e.SegDir = 0, 0
				ret = 2
			}
			break
		}
		if e.SegProgress > 4 { // walked forward past the end
			switch e.RouteType {
			case 0: // one-way: become a stationary NPC at the last waypoint
				e.SegProgress = 4
				ret = 1
			case 1: // restart at home (legacy reads OOB here — see doc comment)
				e.SegProgress, e.SegDir = 0, 0
				continue
			case 2, 3: // ping-pong: turn around (CMob.cpp:593-598)
				e.SegProgress, e.SegDir = 4, 1
				continue
			default: // 4: circular (CMob.cpp:600-604: -1 then the ++ lands on 0)
				e.SegProgress = -1
				continue
			}
			break
		}
		if e.SegListX[e.SegProgress] == 0 {
			continue // unused slot (CMob.cpp:608)
		}
		break // found the next waypoint
	}
	e.SegmentX, e.SegmentY = e.SegListX[e.SegProgress], e.SegListY[e.SegProgress]
	e.WaitTicks = 0
	return ret
}

// mobRetreat backs a ranged mob away from a target that closed to melee reach
// (GetTargetPosDistance, CMob.cpp:892-954): 1+rand%2 tiles away per axis the
// target sits on — X drawn before Y, so at most two rand calls in that order
// (parity). Route-walking the retreat (BASE_GetRoute) is deferred with the rest
// of pathfinding; if the chosen cell is occupied the mob holds position this
// tick. A speed-0 mob never retreats and consumes no rand (CMob.cpp:894).
func (d *Dispatcher) mobRetreat(w *world.World, id int, e, target *world.Entity) {
	if speedZero(e) {
		return
	}
	nx, ny := e.X, e.Y
	if target.X > e.X {
		nx -= int16(1 + w.Rand().Intn(2))
	} else if target.X < e.X {
		nx += int16(1 + w.Rand().Intn(2))
	}
	if target.Y > e.Y {
		ny -= int16(1 + w.Rand().Intn(2))
	} else if target.Y < e.Y {
		ny += int16(1 + w.Rand().Intn(2))
	}
	if nx == e.X && ny == e.Y {
		return
	}
	// With the height grid loaded, walk the retreat as a route toward the chosen
	// cell (the original feeds it through BASE_GetRoute, CMob.cpp:931) and land
	// wherever the terrain allows — never through a wall.
	if d.heights != nil {
		rx, ry, moved := route.Next(d.heights, int(e.X), int(e.Y), int(nx), int(ny), 2)
		if !moved {
			return
		}
		nx, ny = int16(rx), int16(ry)
	}
	if occ, ok := w.EntityAt(nx, ny); ok && occ != id {
		return
	}
	oldX, oldY := e.X, e.Y
	w.SetEntityPos(id, nx, ny)

	body := protocol.MsgActionBody{PosX: oldX, PosY: oldY, Speed: 2, TargetX: nx, TargetY: ny}
	d.moveMulticast(w, id, oldX, oldY, protocol.MsgAction, body.Encode())
}

// mobDistance is BASE_GetDistance (Basedef.cpp:6484): a rounded-Euclidean lookup
// for deltas up to 6 (g_pDistanceTable, Basedef.cpp:180-189), max+1 beyond. This
// is the reach metric of the BattleProcessor — NOT Chebyshev (e.g. a 3,3 diagonal
// is distance 4, so it does not fit a reach-4 attack the way a 4,0 straight shot
// does).
func mobDistance(x1, y1, x2, y2 int16) int {
	dx, dy := abs16(x1-x2), abs16(y1-y2)
	if dx <= 6 && dy <= 6 {
		return int(distanceTable[dy][dx])
	}
	if dx > dy {
		return dx + 1
	}
	return dy + 1
}

// distanceTable is g_pDistanceTable[7][7] (Basedef.cpp:180-189), indexed [dy][dx].
var distanceTable = [7][7]uint8{
	{0, 1, 2, 3, 4, 5, 6},
	{1, 1, 2, 3, 4, 5, 6},
	{2, 2, 3, 4, 4, 5, 6},
	{3, 3, 4, 4, 5, 5, 6},
	{4, 4, 4, 5, 5, 5, 6},
	{5, 5, 5, 5, 5, 6, 6},
	{6, 6, 6, 6, 6, 6, 6},
}

// mobStep moves the mob one tile toward its combat target. With the height grid
// loaded the walk aims at the target's NW-adjacent cell — GetTargetPos always
// chases (tx-1, ty-1), CMob.cpp:1034.
func (d *Dispatcher) mobStep(w *world.World, id int, e, target *world.Entity) {
	if fixedFace(e) {
		return
	}
	if speedZero(e) {
		d.mobJump(w, id, e, target.X-1, target.Y-1)
		return
	}
	tx, ty := target.X, target.Y
	if d.heights != nil {
		tx, ty = tx-1, ty-1
	}
	d.stepToward(w, id, e, tx, ty)
}

// stepToward advances the mob one tile toward (tx,ty) and broadcasts the move so
// clients animate it. With the height grid loaded the step comes from the
// BASE_GetRoute walk (route.Next), so mobs slide around walls/water instead of
// pushing into them; without the grid (tests, maps not mounted) it falls back to
// the blind Chebyshev step. Returns false when the mob could not move.
//
// Cadence divergence (UNVERIFIED): the original AI cycle runs every SECBATTLE=8s
// and jumps speed*8/4 route tiles per cycle (≈1-2 tiles/s, client animates); we
// advance 1 route tile per 1s tick — same path, same order of visited cells
// (each route step applies the same greedy rule), smoother pace.
//
// If the chosen cell is occupied the mob holds position this tick rather than
// stacking on another entity (the pMobGrid check in GetTargetPos).
func (d *Dispatcher) stepToward(w *world.World, id int, e *world.Entity, tx, ty int16) bool {
	var nx, ny int16
	if d.heights != nil {
		rx, ry, moved := route.Next(d.heights, int(e.X), int(e.Y), int(tx), int(ty), 1)
		if !moved {
			return false // stuck against terrain (Route[0]==0): hold, never clip through
		}
		nx, ny = int16(rx), int16(ry)
	} else {
		nx = e.X + step(tx-e.X)
		ny = e.Y + step(ty-e.Y)
		if nx == e.X && ny == e.Y {
			return false
		}
	}
	if occ, ok := w.EntityAt(nx, ny); ok && occ != id {
		return false
	}
	oldX, oldY := e.X, e.Y
	w.SetEntityPos(id, nx, ny)

	body := protocol.MsgActionBody{PosX: oldX, PosY: oldY, Speed: 2, TargetX: nx, TargetY: ny}
	d.moveMulticast(w, id, oldX, oldY, protocol.MsgAction, body.Encode())
	return true
}

// patrolNPCs are the service-NPC templates that still walk their route. The legacy
// walks every NPC with one; by the user's choice shopkeepers stay where placed.
var patrolNPCs = map[string]bool{
	"Patrulha": true, "Patrulha_": true, "Patrulha__": true, "Jardineiro": true, "Merc_Zakum": true,
}

// speedZero is the legacy AttackRun&15 == 0 test: towers, cannons, kings.
func speedZero(e *world.Entity) bool { return e.AttackRun&0x0F == 0 }

// fixedFace reports the faces that never chase or patrol (CMob.cpp:1010, 1191).
func fixedFace(e *world.Entity) bool { return e.Equip[0].Index == 219 || e.Equip[0].Index == 220 }

// mobJump is the speed-0 chase: GetTargetPos sets Next to the target's cell
// (minus one) with no route (CMob.cpp:1017-1024), then GetEmptyMobGrid and a
// MSG_Action move the mob there at once (ProcessSecMinTimer.cpp:2443-2461).
func (d *Dispatcher) mobJump(w *world.World, id int, e *world.Entity, tx, ty int16) {
	nx, ny, ok := tx, ty, true
	if occ, taken := w.EntityAt(tx, ty); taken && occ != id {
		nx, ny, ok = w.EmptyCellNear(tx, ty)
	}
	if !ok || (nx == e.X && ny == e.Y) {
		return
	}
	oldX, oldY := e.X, e.Y
	w.SetEntityPos(id, nx, ny)

	body := protocol.MsgActionBody{PosX: oldX, PosY: oldY, Speed: 1, TargetX: nx, TargetY: ny} // BASE_GetSpeed floor
	d.moveMulticast(w, id, oldX, oldY, protocol.MsgAction, body.Encode())
}

// step returns the unit move (-1/0/+1) toward a delta, for an 8-direction step.
func step(delta int16) int16 {
	switch {
	case delta > 0:
		return 1
	case delta < 0:
		return -1
	default:
		return 0
	}
}

// chebyshev is the king-move distance between two grid cells (matches the world's
// in-view metric).
func chebyshev(x1, y1, x2, y2 int16) int {
	dx := abs16(x1 - x2)
	dy := abs16(y1 - y2)
	if dx > dy {
		return dx
	}
	return dy
}

func abs16(v int16) int {
	if v < 0 {
		return int(-v)
	}
	return int(v)
}

// mobManaControl is the Controle de Mana (affect 18) branch of the mob melee hit
// (ProcessSecMinTimer.cpp:2310-2333). It differs from the player-attack version:
// the mana pays half the damage, overflow is added back to the damage, and the
// divisor is 80.
func (d *Dispatcher) mobManaControl(w *world.World, ts *world.Session, target *world.Entity, dmg int) int {
	if ts == nil || !target.HasAffect(18) || target.MP <= effectiveMaxMP(target)/100*10 {
		return dmg
	}
	mana := target.MP - int32(dmg>>1)
	if mana < 0 {
		dmg -= int(mana)
		mana = 0
	}
	target.MP = mana
	ts.ReqMp -= int32(dmg >> 1)
	setReqMp(ts, target)
	d.sendSetHpMp(w, ts, target)
	return ((dmg >> 1) + (dmg << 4)) / 80
}

// mobHitHpLoss is the HP a mob melee hit removes. Fairies 786/1936/1937 in
// Equip[13] divide it by their raw sanc (min 2) times 2/10/1000
// (ProcessSecMinTimer.cpp:2336-2370); the client still sees the full damage.
func mobHitHpLoss(target *world.Entity, dmg int) int32 {
	mult := 0
	switch target.Equip[fairyEquipSlot].Index {
	case 786:
		mult = 2
	case 1936:
		mult = 10
	case 1937:
		mult = 1000
	}
	if mult == 0 {
		return int32(dmg)
	}
	return int32(dmg / (max(itemRawSanc(target.Equip[fairyEquipSlot]), 2) * mult))
}

// mobAttackSkill is the skill/motion half of GetAttack (GetFunc.cpp:1424-1621):
// a melee-range (<3) mob shows SkillBar[0]/[1], a ranged one SkillBar[2]/[3], and
// a d100 roll then picks the skill whose element (InstanceType-2) scales the hit
// by the target's resist. resist -1 means a plain physical hit. RNG order follows
// the legacy: motion roll, special2 roll, skill roll (then BASE_GetDamage).
//
// shortcut: the InstanceType-6 self/leader heal (GetFunc.cpp:1590-1608) is not
// ported — the mob attacks instead; add it if healer mobs matter.
func (d *Dispatcher) mobAttackSkill(w *world.World, e, target *world.Entity) (motion uint8, skillIndex int16, resist int) {
	resist = -1
	w.Rand().Intn(3) // sm->Motion = rand()%3+4, overwritten below for mobs
	bar := [4]int{}
	for i := range bar {
		bar[i] = int(npcSkillBar(e, i))
	}
	// GetAttackArea (GetFunc.cpp:1790-1986).
	special, special2 := bar[0], bar[1]
	if chebyshev(e.X, e.Y, target.X, target.Y) >= 3 {
		special, special2 = bar[2], bar[3]
	}
	if special == skillBarEmpty {
		special = -1
	}
	switch special {
	case 121:
		skillIndex = 103
	case 122:
		skillIndex = 105
	case 123, 124:
		skillIndex = 101
	case 125, 126, 127:
		skillIndex = 40
	case 128:
		skillIndex = 33
	default:
		skillIndex = int16(special)
	}
	if special2 != 0 {
		motion = 4
		r := w.Rand().Intn(4)
		switch special2 {
		case 3:
			if r <= 1 {
				motion++
			}
		case 6:
			if r > 1 {
				motion += 2
			} else {
				motion++
			}
		case 7:
			if r == 1 {
				motion++
			} else {
				motion += 2
			}
		case 15:
			motion += uint8(r) // 1,2,3 add 1,2,3
		case 24:
			if r > 1 {
				motion += 4
			} else {
				motion += 3
			}
		case 27:
			motion += [4]uint8{0, 1, 3, 4}[r]
		case 23:
			motion += [4]uint8{0, 1, 2, 4}[r]
		}
	}
	if special == 128 {
		motion = 252 // sm->Motion = -4 as a byte
	}
	roll := w.Rand().Intn(100)
	pick := -1
	switch {
	case bar[0] != skillBarEmpty && roll <= 49:
		pick = bar[0]
	case bar[1] != skillBarEmpty && roll >= 50 && roll <= 84:
		pick = bar[1]
	case bar[2] != skillBarEmpty && roll >= 85:
		pick = bar[2]
	}
	if pick >= 0 {
		skillIndex = int16(pick)
		if d.spells != nil {
			if sp, ok := d.spells.Get(pick); ok {
				resist = sp.InstanceType - 2
			}
		}
	}
	return motion, skillIndex, resist
}

// mobSkillParry: skills 79 and 22 cut the target's dodge to 30%
// (ProcessSecMinTimer.cpp:2218).
func mobSkillParry(rate int, skillIndex int16) int {
	if skillIndex == 79 || skillIndex == 22 {
		return 30 * rate / 100
	}
	return rate
}

// Kefra's area skills (ProcessSecMinTimer.cpp:2180): Raio Vermelho, Empurrão,
// Chão de espinhos.
const (
	kefraSkillRay    = 109
	kefraSkillPush   = 110
	kefraSkillThorns = 111
)

// mobAreaHpLoss is mobHitHpLoss for the area attack (Server.cpp:10066-10100),
// where fairy 786 divides by the bare sanc (no x2).
func mobAreaHpLoss(target *world.Entity, dmg int) int32 {
	if target.Equip[fairyEquipSlot].Index == 786 {
		return int32(dmg / max(itemRawSanc(target.Equip[fairyEquipSlot]), 2))
	}
	return mobHitHpLoss(target, dmg)
}

// mobAreaAttack is GetAttackArea + MobAttack (GetFunc.cpp:1690, Server.cpp:9866):
// one MSG_Attack hitting every live player in the mob's EnemyList. Skill 109
// becomes 110 (40%) or 111 (40%); 110/111 hit for a flat 500+rand(200), 109 for
// the normal BASE_GetDamage. Each player then rolls parry and takes the same
// mount/Controle de Mana/fairy steps as the single-target hit.
//
// shortcut: per-target skill re-roll/resist of GetAttackArea is folded into the
// one skill above, and pets in the EnemyList are skipped.
func (d *Dispatcher) mobAreaAttack(w *world.World, id int, e *world.Entity) {
	skill := int16(kefraSkillRay)
	if r := w.Rand().Intn(100); r < 40 {
		skill = kefraSkillPush
	} else if r < 80 {
		skill = kefraSkillThorns
	}
	body := protocol.MsgAttackBody{
		CurrentHp: -1, CurrentMp: -1, ReqMp: -1, PosX: uint16(e.X), PosY: uint16(e.Y), TargetX: uint16(e.X), TargetY: uint16(e.Y),
		AttackerID: uint16(id), SkillIndex: skill,
	}
	var hit []*world.Entity
	for _, tid := range e.EnemyList {
		if !world.IsPlayer(tid) || tid == 0 {
			continue
		}
		target := w.Entity(tid)
		ts := w.Session(tid)
		if target == nil || ts == nil || target.HP <= 0 || sameKingdom(e.Clan, target.Clan) {
			continue
		}
		var dmg int
		if skill == kefraSkillRay {
			dmg = combat.Damage(w.Rand(), int(e.Damage)+int(d.weaponDamage(e)), int(target.AC), 0)
		} else {
			dmg = 500 + w.Rand().Intn(200)
		}
		if dmg > 0 && target.ReflectDamage > 0 {
			dmg = max(dmg-int(target.ReflectDamage), 0)
		}
		if dmg > 0 {
			if miss := combat.ResolveParry(w.Rand(), -1, d.parryRate(e, target), target.Rsv&world.RsvBlock != 0); miss != 0 {
				dmg = miss
			}
		}
		if dmg > 0 {
			var mountLoss int
			dmg, mountLoss = mountAbsorb(target, dmg)
			dmg = d.mobManaControl(w, ts, target, dmg)
			target.HP = max(target.HP-mobAreaHpLoss(target, dmg), 0)
			damageReqHp(ts, target, int32(dmg))
			if mountLoss > 0 {
				d.processAdultMount(w, ts, target, mountLoss)
			}
			hit = append(hit, target)
		}
		body.Dam = append(body.Dam, protocol.DamEntry{TargetID: int32(tid), Damage: int32(dmg)})
		if len(body.Dam) == protocol.MaxTarget {
			break
		}
	}
	if len(body.Dam) == 0 {
		return
	}
	payload := body.Encode()
	w.ForEachInView(id, func(vs *world.Session, _ *world.Entity) {
		w.SendTo(vs, protocol.Header{Type: protocol.MsgAttack, ID: protocol.IDScene}, payload)
	})
	for _, target := range hit {
		d.mobHitPlayerAfter(w, id, e, target)
	}
}
