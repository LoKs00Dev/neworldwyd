package handler

import (
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/worldevents"
)

// Guerra de Reinos: weekday war between Hekalotia (clan 7, points[0]) and
// Akelonia (clan 8, points[1]) while the newbie event is on (Server.cpp:7165-7206).
// The legacy has no winner: towers never die for good and the winner/+5% EXP
// block (MobKilled.cpp:2635) is unreachable.

// kingdomWarHour is "RVRHour 23" of gameconfig.txt, in server local time.
const kingdomWarHour = 23

const (
	msgKingdomWarSoon  = "Guerra de Reino ser\xe1 iniciada ap\xf3s 5 minutos."
	msgKingdomWarStart = "A Guerra entre Reinos foi iniciada."
	msgKingdomWarEnd   = "T\xe9rmino da Guerra entre Reinos"
	msgKingdomTower    = "A torre do reino foi destru\xedda"
	msgNoWarTeleport   = "N\xe3o \xe9 poss\xedvel se teleportar em guerras!" // _NN_TP_DENY
)

var (
	// kingdomWarField is where the war is fought and the scoreboard shown.
	kingdomWarField = areaBox{1017, 1911, 1290, 2183}
	// kingdomWarClearBox is emptied when the war ends.
	kingdomWarClearBox = areaBox{1020, 1916, 1286, 2178}
	// kingdomWarScoreArea is AREA_RVR (Basedef.h:468). It does not cover the war
	// field; kept as the legacy has it.
	kingdomWarScoreArea = areaBox{1710, 1755, 1968, 1995}
	// kingdomWarTeleportCmds are the commands the war disables.
	kingdomWarTeleportCmds = map[string]bool{"armia": true, "azran": true, "torre": true, "erion": true, "gelo": true, "kefra": true}
)

// kingdomWar is RvRState (0 idle, 1 called, 2 open, 3 closing) and the score.
type kingdomWar struct {
	state  uint8
	points [2]int16
}

// status is g_pRvrWar.Status: the towers are up.
func (k kingdomWar) status() bool { return k.state >= 2 }

func (d *Dispatcher) tickKingdomWar(w *world.World) {
	if d.tickCount%kingdomTickPeriod == 0 {
		d.showKingdomScore(w)
	}
	if d.tickCount%weatherTickPeriod != 0 {
		return
	}
	now := d.now()
	if !d.expEvents.NewbieEvent || now.Weekday() == time.Saturday || now.Weekday() == time.Sunday || now.Hour() != kingdomWarHour {
		return
	}
	switch minute := now.Minute(); {
	case d.rvr.state == 0 && minute < 5:
		d.rvr.state = 1
		d.noticeAll(w, msgKingdomWarSoon)
	case d.rvr.state == 1 && minute >= 5:
		d.rvr = kingdomWar{state: 2}
		for _, gen := range []int{world.KingdomWarBlueTower, world.KingdomWarRedTower} {
			d.revealSpawned(w, w.GenerateMob(gen))
		}
		d.noticeAll(w, msgKingdomWarStart)
	case d.rvr.state == 2 && minute >= 29:
		d.rvr.state = 3
	case d.rvr.state == 3 && minute == 34:
		d.clearArea(w, kingdomWarClearBox)
		var towers []int
		w.ForEachMob(func(id int, e *world.Entity) {
			if world.IsKingdomWarGenerator(int(e.GenIndex)) {
				towers = append(towers, id)
			}
		})
		for _, id := range towers {
			w.RemoveGeneratorMob(id, 3)
		}
		d.rvr = kingdomWar{}
		d.noticeAll(w, msgKingdomWarEnd)
	}
}

func (d *Dispatcher) noticeAll(w *world.World, text string) {
	w.ForEachPlaying(-1, func(s *world.Session, _ *world.Entity) { d.sendClientMessage(w, s, text) })
}

// showKingdomScore sends the scoreboard to the war field every six seconds, war
// or not (ProcessSecMinTimer.cpp:539).
func (d *Dispatcher) showKingdomScore(w *world.World) {
	body := protocol.EncodeMobCounter(d.rvr.points[0], d.rvr.points[1])
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if e.X >= kingdomWarField.x1 && e.X < kingdomWarField.x2 && e.Y >= kingdomWarField.y1 && e.Y < kingdomWarField.y2 {
			w.SendTo(s, protocol.Header{Type: protocol.MsgMobCounter, ID: protocol.IDScene}, body)
		}
	})
}

func (d *Dispatcher) sendKingdomScore(w *world.World, s *world.Session) {
	w.SendTo(s, protocol.Header{Type: protocol.MsgMobCounter, ID: uint16(s.Conn)},
		protocol.EncodeMobCounter(d.rvr.points[0], d.rvr.points[1]))
}

// kingdomTowerKilled revives a war tower and scores for the other side
// (MobKilled.cpp:172-259). It reports whether mob was a war tower.
func (d *Dispatcher) kingdomTowerKilled(w *world.World, mob *world.Entity) bool {
	if !world.IsKingdomWarGenerator(int(mob.GenIndex)) {
		return false
	}
	mob.HP = mob.MaxHP
	body := protocol.EncodeCreateMobBody(d.createMobFrom(mob, 0))
	w.ForEachInView(mob.ID, func(s *world.Session, _ *world.Entity) {
		w.SendTo(s, protocol.Header{Type: protocol.MsgCreateMob, ID: protocol.IDScene}, body)
	})
	side := 0
	if mob.GenIndex == world.KingdomWarBlueTower {
		side = 1
	}
	d.rvr.points[side] += 25
	// Collected first: the teleport changes who the area holds.
	var inside []*world.Session
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if kingdomWarScoreArea.contains(e.X, e.Y) {
			inside = append(inside, s)
		}
	})
	for _, s := range inside {
		d.sendClientMessage(w, s, msgKingdomTower)
		e := w.Entity(s.Conn)
		if e == nil || !d.rvr.status() {
			continue
		}
		switch e.Clan {
		case clanHekalotia:
			d.doTeleport(w, s, 1754+int16(w.Rand().Intn(4)), 1971+int16(w.Rand().Intn(20)))
		case clanAkelonia:
			d.doTeleport(w, s, 1711+int16(w.Rand().Intn(4)), 1971+int16(w.Rand().Intn(20)))
		}
	}
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if kingdomWarScoreArea.contains(e.X, e.Y) {
			d.sendKingdomScore(w, s)
		}
	})
	return true
}

// kingdomWarKillPoint scores a rival kill made in AREA_RVR (MobKilled.cpp:357-396).
func (d *Dispatcher) kingdomWarKillPoint(killer, victim *world.Entity) {
	if d.rvr.status() && enemyKingdoms(killer.Clan, victim.Clan) && kingdomWarScoreArea.contains(victim.X, victim.Y) {
		d.rvr.points[killer.Clan-clanHekalotia]++
	}
}

// kingdomWarRespawn returns a player slain by the rival kingdom on the war field
// to their base with 2 HP, war or not (MobKilled.cpp:3296-3311). The point goes
// to the victim's own side, as in the legacy.
func (d *Dispatcher) kingdomWarRespawn(w *world.World, s *world.Session, victim *world.Entity) {
	if !kingdomWarField.contains(victim.X, victim.Y) {
		return
	}
	var x, y int16
	switch victim.Clan {
	case clanHekalotia:
		x, y = 1061, 2129
	case clanAkelonia:
		x, y = 1237, 1966
	default:
		return
	}
	d.rvr.points[victim.Clan-clanHekalotia]++
	if s == nil {
		return
	}
	victim.HP = 2
	setReqHp(s, victim)
	d.sendScore(w, s, victim)
	d.doTeleport(w, s, x+int16(w.Rand().Intn(2)), y+int16(w.Rand().Intn(2)))
}

// kingdomWarPortal is the Noatum gate at tile (1056,1724) (GetFunc.cpp:969-992):
// during the war it leads to the clan's base, otherwise to the desert.
func (d *Dispatcher) kingdomWarPortal(w *world.World, s *world.Session, e *world.Entity) {
	x, y := int16(1164), int16(1720)
	if d.rvr.status() {
		d.sendKingdomScore(w, s)
		switch e.Clan {
		case clanHekalotia:
			x, y = 1061, 2129
		case clanAkelonia:
			x, y = 1237, 1966
		default:
			return
		}
	}
	x, y, ok := d.freeCellAtOrNear(w, x+int16(w.Rand().Intn(3)), y+int16(w.Rand().Intn(3)))
	if ok {
		d.doTeleport(w, s, x, y)
	}
}

// warBlocksTeleport reports whether a war swallows the teleport command cmd
// (_MSG_MessageWhisper.cpp:742-860): during the call to arms the player is told
// why; once open the legacy treats the command as a whisper to nobody.
func (d *Dispatcher) warBlocksTeleport(w *world.World, s *world.Session, cmd string) bool {
	tower := d.events.tower.Phase()
	if !kingdomWarTeleportCmds[cmd] || (d.rvr.state == 0 && tower == worldevents.TowerIdle && d.castleWar.state == 0) {
		return false
	}
	if d.rvr.state == 1 || tower == worldevents.TowerAnnounced || d.castleWar.state == 1 {
		d.sendClientMessage(w, s, msgNoWarTeleport)
	} else {
		d.notify(w, s, NoticeNotConnected)
	}
	return true
}
