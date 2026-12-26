package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

const (
	kingdomTickPeriod = 6
	envEffectWall     = 32
	kingHarabardGen   = 8
	kingGlantuarGen   = 9
)

var (
	blueKingdomBoxes = [...]areaBox{
		{1050, 2108, 1070, 2146},
		{1066, 2133, 1098, 2146},
	}
	redKingdomBoxes = [...]areaBox{
		{1230, 1947, 1245, 1988},
		{1204, 1948, 1231, 1962},
	}
	kingdom1Room = areaBox{1676, 1556, 1776, 1636}
	kingdom2Room = areaBox{1676, 1816, 1776, 1892}
)

// sameKingdom reports the two explicit legacy kingdom alliances used by
// _MSG_Attack's isFrag gate. Plain clan equality is not enough: the remaining
// clans keep their distinct g_pClanTable and event semantics.
func sameKingdom(a, b uint8) bool {
	return a == b && (a == clanHekalotia || a == clanAkelonia)
}

// tickKingdomRvR ports the six-second kingdom wall pulse and the minute-delayed
// throne-room clear state machines (ProcessSecMinTimer.cpp:1702-1713,2621-2643).
func (d *Dispatcher) tickKingdomRvR(w *world.World) {
	if d.tickCount%kingdomTickPeriod == 0 {
		for _, box := range blueKingdomBoxes {
			d.sendEnvEffectKingdom(w, box, clanHekalotia)
		}
		for _, box := range blueKingdomBoxes {
			d.sendDamageKingdom(w, box, clanHekalotia)
		}
		for _, box := range redKingdomBoxes {
			d.sendEnvEffectKingdom(w, box, clanAkelonia)
		}
		for _, box := range redKingdomBoxes {
			d.sendDamageKingdom(w, box, clanAkelonia)
		}
	}
	if d.tickCount%weatherTickPeriod == 0 {
		d.advanceKingdomClear(w, &d.events.kingdom1, kingdom1Room)
		d.advanceKingdomClear(w, &d.events.kingdom2, kingdom2Room)
	}
}

// sendEnvEffectKingdom ports SendEnvEffectKingdom (SendFunc.cpp:495-539).
func (d *Dispatcher) sendEnvEffectKingdom(w *world.World, box areaBox, exempt uint8) {
	hasEnemy := false
	w.ForEachPlaying(-1, func(_ *world.Session, e *world.Entity) {
		if box.containsExclusive(e.X, e.Y) && e.Clan != exempt {
			hasEnemy = true
		}
	})
	if hasEnemy {
		sendEnvEffectBox(w, box)
	}
}

// sendEnvEffectBox multicasts the wall effect for box from its centre, the
// GridMulticast tail of the SendEnvEffect* family.
func sendEnvEffectBox(w *world.World, box areaBox) {
	body := protocol.EncodeEnvEffect(box.x1, box.y1, box.x2, box.y2, envEffectWall, 0)
	cx, cy := box.center()
	w.ForEachInViewAt(cx, cy, -1, func(s *world.Session, _ *world.Entity) {
		w.SendTo(s, protocol.Header{Type: protocol.MsgEnvEffect, ID: protocol.IDScene}, body)
	})
}

// sendDamageKingdom ports SendDamageKingdom (Server.cpp:6024-6079).
func (d *Dispatcher) sendDamageKingdom(w *world.World, box areaBox, exempt uint8) {
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if e.HP <= 0 || !box.contains(e.X, e.Y) || e.Clan == exempt {
			return
		}
		dmg := effectiveMaxHP(e) / 10
		if e.HP <= dmg {
			dmg = e.HP - 1
		}
		d.applyEnvDamage(w, s, e, dmg)
	})
}

func (d *Dispatcher) kingdomKingKilled(w *world.World, mob *world.Entity) {
	switch mob.GenIndex {
	case kingHarabardGen:
		d.events.kingdom1 = 1
		d.noticeArea(w, kingdom1Room, "Reiniciar reino Hekalotia para guerreiro do rei Harbalade.") // _NN_King1_Killed, MobKilled.cpp:1797
	case kingGlantuarGen:
		d.events.kingdom2 = 1
		d.noticeArea(w, kingdom2Room, "Reiniciar reino Akelonia para guerreiro do rei Glentowat.") // _NN_King2_Killed, :1802
	}
}

func (d *Dispatcher) advanceKingdomClear(w *world.World, state *uint8, box areaBox) {
	switch *state {
	case 1:
		*state = 2
	case 2:
		*state = 0
		d.clearArea(w, box)
	}
}

// noticeArea is the best available SendNoticeArea equivalent. The exact legacy
// localized strings are UNVERIFIED; delivery scope and transition are exact.
func (d *Dispatcher) noticeArea(w *world.World, box areaBox, message string) {
	// SendNoticeArea is a SendClientMessage panel per player (SendFunc.cpp:247-257).
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if box.contains(e.X, e.Y) {
			d.sendClientMessage(w, s, message)
		}
	})
}
