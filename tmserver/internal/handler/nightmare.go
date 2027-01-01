package handler

import (
	"math"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

var nightmareGenerators = [3][2]int{{2368, 2375}, {2377, 2384}, {2385, 2394}}

// nightmareGuards are the NPCGener blocks of the NPCs the party has to protect
// (one per map, max 1 each): they live from the opening of a cycle to its end.
// The boot-time map clear used to delete them for good.
var nightmareGuards = [3][2]int{{270, 274}, {285, 291}, {302, 309}}
var nightmareOrigins = [3][2]int16{{19, 15}, {16, 16}, {19, 13}}
var nightmareDestinations = [3][2]int16{{1304, 335}, {1083, 308}, {1204, 152}}
var nightmareArcaneParty = [world.MaxParty][2]int16{
	{1204, 152}, {1217, 155}, {1195, 175}, {1182, 174},
	{1171, 190}, {1189, 196}, {1209, 182}, {1226, 190},
	{1230, 174}, {1247, 184}, {1224, 190}, {1211, 165},
}

// nightmareOpening identifies the latest local calendar occurrence, including
// Mystic/Arcane cycles that started in the previous hour.
func nightmareOpening(now time.Time, kind int) time.Time {
	now = now.In(time.Local)
	minute := now.Minute()/20*20 + kind*5
	opening := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), minute, 0, 0, time.Local)
	if opening.After(now) {
		opening = opening.Add(-20 * time.Minute)
	}
	return opening
}

// Opens each round as ProcessSecMinTimer.cpp:1440-1482; the Calabouço block
// that follows it there (1490-1550) is not ported by the owner's decision.
func (d *Dispatcher) tickNightmare(w *world.World) {
	now := d.now()
	st := w.NightmareState()
	for kind := range st.Cycles {
		cycle := &st.Cycles[kind]
		opening := nightmareOpening(now, kind)
		// A backward wall-clock correction must not replay a completed cycle.
		if st.Initialized && opening.Unix() < cycle.OpeningUnix {
			continue
		}
		if !st.Initialized || opening.Unix() != cycle.OpeningUnix {
			d.clearNightmare(w, kind)
			// A restart cannot reconstruct a partially admitted round. Only the
			// next opening crossed by this process becomes available.
			*cycle = world.NightmareCycle{OpeningUnix: opening.Unix(), Available: st.Initialized || now.Equal(opening)}
			if cycle.Available {
				for idx := nightmareGuards[kind][0]; idx <= nightmareGuards[kind][1]; idx++ {
					ids := w.GenerateMob(idx)
					d.nightmareGuardTotal[kind] += len(ids)
					// Martin carries an NPC type, so it would be a town NPC: no AI
					// and untargetable. The legacy loop has no such gate; it must
					// walk and fight like the Kefra boss.
					for _, id := range ids {
						if m := w.Entity(id); m != nil {
							m.NonCombatNPC, m.MobsOnly = false, true
						}
					}
					d.revealSpawned(w, ids)
				}
			}
		}
		// The client hides the counter 6 s after the last refresh, so it is re-sent
		// every 3 ticks (1 s each) while the round runs.
		if cycle.Available && d.nightmareGuardTotal[kind] > 0 && d.tickCount%3 == 0 {
			d.broadcastNightmareCount(w, kind)
		}
		elapsed := now.Unix() - cycle.OpeningUnix
		if elapsed >= 19*60 && !cycle.Finished {
			d.clearNightmare(w, kind)
			cycle.Finished, cycle.Available, cycle.Admissions = true, false, 0
			d.log.Info("nightmare ended", "kind", kind, "opening", cycle.OpeningUnix)
		}
		if cycle.Available && !cycle.Started && elapsed >= 4*60 && elapsed < 19*60 {
			cycle.Started = true
			participants := 0
			w.ForEachPlayer(func(s *world.Session, e *world.Entity) {
				if world.NightmareMap(e.X, e.Y) == kind {
					participants++
					sendNightmareTime(w, s, int32(19*60-elapsed))
					d.sendNightmareCount(w, s, kind)
				}
			})
			if participants > 0 {
				for idx := nightmareGenerators[kind][0]; idx <= nightmareGenerators[kind][1]; idx++ {
					ids := w.GenerateMob(idx)
					if len(ids) == 0 {
						d.log.Warn("nightmare generator produced no mobs", "generator", idx)
					}
					d.revealSpawned(w, ids)
				}
			}
			d.log.Info("nightmare started", "kind", kind, "players", participants)
		}
	}
	st.Initialized = true
	w.SetNightmareState(st)
}

// nightmareGuardCount returns the living guards of a map and how many opened the
// round; the client shows it as "alive / total" and the EXP shrinks with it.
func (d *Dispatcher) nightmareGuardCount(w *world.World, kind int) (alive, total int) {
	w.ForEachMob(func(_ int, e *world.Entity) {
		if e.HP > 0 && e.MobsOnly && int(e.GenIndex) >= nightmareGuards[kind][0] && int(e.GenIndex) <= nightmareGuards[kind][1] {
			alive++
		}
	})
	return alive, d.nightmareGuardTotal[kind]
}

func (d *Dispatcher) sendNightmareCount(w *world.World, s *world.Session, kind int) {
	alive, total := d.nightmareGuardCount(w, kind)
	if total > 0 {
		// The client hides this text 6 s after the last MsgMobLeft (TMFieldScene
		// FrameMove, m_dwRemainTime) and only that packet refreshes the clock, so it
		// goes first; MsgRemainPair then replaces its text with "alive / total".
		w.SendTo(s, protocol.Header{Type: protocol.MsgMobLeft, ID: protocol.IDScene}, protocol.EncodeStandardParm(int32(alive)))
		w.SendTo(s, protocol.Header{Type: protocol.MsgRemainPair, ID: protocol.IDScene}, protocol.EncodeStandardParm2(int32(alive), int32(total)))
	}
}

func (d *Dispatcher) broadcastNightmareCount(w *world.World, kind int) {
	w.ForEachPlayer(func(s *world.Session, e *world.Entity) {
		if world.NightmareMap(e.X, e.Y) == kind {
			d.sendNightmareCount(w, s, kind)
		}
	})
}

// Removes the map's mobs as DeleteMobMapa (Server.cpp:9655-9667).
func (d *Dispatcher) clearNightmare(w *world.World, kind int) {
	d.nightmareGuardTotal[kind] = 0
	w.ForEachPlayer(func(s *world.Session, e *world.Entity) {
		if world.NightmareMap(e.X, e.Y) == kind {
			w.SendTo(s, protocol.Header{Type: protocol.MsgRemainStart, ID: protocol.IDScene}, protocol.EncodeStandardParm(0)) // hide the counter
		}
	})
	for idx := nightmareGuards[kind][0]; idx <= nightmareGuards[kind][1]; idx++ {
		w.ClearGenerator(idx)
	}
	for idx := nightmareGenerators[kind][0]; idx <= nightmareGenerators[kind][1]; idx++ {
		w.ClearGenerator(idx)
	}
	w.ForEachMob(func(id int, e *world.Entity) {
		if world.NightmareMap(e.X, e.Y) == kind {
			w.DespawnMob(id, 0)
		}
	})
	w.ForEachPlayer(func(s *world.Session, e *world.Entity) {
		if world.NightmareMap(e.X, e.Y) != kind {
			return
		}
		if e.HP <= 0 {
			e.HP = 2
			s.ReqHp = 2
			d.sendScore(w, s, e)
			d.sendSetHpMp(w, s, e)
		}
		d.recall(w, s, e)
	})
}

func sendNightmareTime(w *world.World, s *world.Session, seconds int32) {
	w.SendTo(s, protocol.Header{Type: protocol.MsgStartTime, ID: protocol.IDScene}, protocol.EncodeStandardParm(seconds))
}

func nightmareClass(kind int, class uint8) bool {
	switch kind {
	case 0:
		return class == classMasterMortal
	case 1:
		return class == classMasterArch
	case 2:
		return class == classMasterCelestial || class == classMasterCelestialCS || class == classMasterSCelestial
	default:
		return false
	}
}

func (d *Dispatcher) useNightmareScroll(w *world.World, s *world.Session, e *world.Entity, src, kind int) {
	d.tickNightmare(w)
	reject := func(message string) {
		w.SendTo(s, protocol.Header{Type: protocol.MsgMessagePanel}, protocol.EncodeMessagePanelBody(message))
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	}
	if s.Trade.Active || s.TradeMode != 0 {
		reject("Encerre a troca antes de entrar no Pesadelo.")
		return
	}
	if e.X/128 != nightmareOrigins[kind][0] || e.Y/128 != nightmareOrigins[kind][1] {
		reject(noticeText[NoticeCantUseHere]) // _MSG_UseItem.cpp:2552,2656,2760
		return
	}
	if e.Leader != 0 && e.Leader != -1 {
		reject(msgRuneQuestLeader) // _NN_Party_Leader_Only
		return
	}
	if !nightmareClass(kind, e.ClassMaster) {
		reject([3]string{"Entrada permitida somente \xe0 Mortais", "Entrada permitida somente \xe0 Archs", "Entrada permitida somente \xe0 Celestiais"}[kind])
		return
	}
	now := d.now()
	st := w.NightmareState()
	cycle := &st.Cycles[kind]
	remaining := cycle.OpeningUnix + 240 - now.Unix()
	if !cycle.Available || cycle.Started || cycle.Finished || remaining <= 0 || now.Unix() < cycle.OpeningUnix {
		reject("Hor\xe1rio n\xe3o permitido.")
		return
	}
	if kind == 2 && e.NightmareEntries <= 0 {
		reject("Entrada n\xe3o permitida. Cheque sua quantidade de entradas com o comando /nt") //nolint:misspell // Portuguese client text, _MSG_UseItem.cpp:2780
		return
	}
	group := e.Carry[src].Index == int16(3324+kind)
	counted := group || kind == 2
	limit := d.cfg.MaxNightmare
	if limit <= 0 {
		limit = 3
	}
	if counted && cycle.Admissions >= limit {
		reject(msgRuneQuestFull) // _NN_Night_Limited
		return
	}
	// Refuse unavailable content before charging anyone for an empty event.
	for idx := nightmareGenerators[kind][0]; idx <= nightmareGenerators[kind][1]; idx++ {
		if g := w.GeneratorAt(idx); g == nil || len(g.LeaderTmpl) == 0 || (g.MaxGroup > 0 && len(g.FollowerTmpl) == 0) {
			reject("Pesadelo indispon\xedvel. Tente novamente mais tarde.")
			return
		}
	}
	if !d.enterNightmare(w, s, e, kind, 0, int32(remaining)) {
		reject("N\xe3o h\xe1 espa\xe7o no destino.")
		return
	}
	if counted {
		cycle.Admissions++
	}
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	w.SetNightmareState(st)
	if !group {
		return
	}
	seen := map[int]bool{s.Conn: true}
	for i, id := range e.PartyList {
		if !world.IsPlayer(id) || seen[id] {
			continue
		}
		seen[id] = true
		member, ms := w.Entity(id), w.Session(id)
		if member == nil || ms == nil || ms.Mode != world.UserPlay || ms.Trade.Active || ms.TradeMode != 0 || member.HP <= 0 || !nightmareClass(kind, member.ClassMaster) {
			continue
		}
		if kind == 2 && member.NightmareEntries <= 0 {
			continue
		}
		d.enterNightmare(w, ms, member, kind, i, int32(remaining))
	}
}

func (d *Dispatcher) enterNightmare(w *world.World, s *world.Session, e *world.Entity, kind, index int, seconds int32) bool {
	x, y := nightmareDestinations[kind][0], nightmareDestinations[kind][1]
	if kind == 2 {
		x, y = nightmareArcaneParty[index][0], nightmareArcaneParty[index][1]
	}
	if kind != 0 && world.NightmareMap(e.SaveX, e.SaveY) == kind {
		x, y = e.SaveX, e.SaveY
	}
	// Legacy DoTeleport resolves occupied cells. Reserve sequentially within the
	// owner loop so group members cannot overwrite each other's grid entries.
	x, y, ok := w.EmptyCellNear(x, y)
	if !ok || world.NightmareMap(x, y) != kind {
		return false
	}
	if kind == 2 {
		// rand()%1 is zero, but both draws still advance the legacy LCG.
		w.Rand().Intn(1)
		w.Rand().Intn(1)
		e.NightmareEntries--
	}
	d.doTeleport(w, s, x, y)
	sendNightmareTime(w, s, seconds)
	d.sendNightmareCount(w, s, kind)
	return true
}

func (d *Dispatcher) useNightmareDeed(w *world.World, s *world.Session, e *world.Entity, src int) {
	if s.Trade.Active || s.TradeMode != 0 || e.NightmareEntries > math.MaxInt32-13 {
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
		return
	}
	e.NightmareEntries += 13
	e.LastNightmareUse = d.now().Unix()
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	d.sendKefraBalance(w, s, e.NightmareEntries)
}

func (d *Dispatcher) nightmareMobKilled(w *world.World, mob *world.Entity) {
	if mob.MobsOnly {
		for kind, span := range nightmareGuards {
			if int(mob.GenIndex) >= span[0] && int(mob.GenIndex) <= span[1] {
				mob.HP = 0 // not counted as alive while the despawn is pending
				d.broadcastNightmareCount(w, kind)
			}
		}
		return
	}
	kind := world.NightmareGenerator(int(mob.GenIndex))
	if kind < 0 || mob.Summoner != 0 {
		return
	}
	st := w.NightmareState()
	cycle := st.Cycles[kind]
	now := d.now().Unix()
	if !cycle.Available || !cycle.Started || now < cycle.OpeningUnix+240 || now >= cycle.OpeningUnix+19*60 {
		return
	}
	d.revealSpawned(w, w.GenerateMob(int(mob.GenIndex)))
}
