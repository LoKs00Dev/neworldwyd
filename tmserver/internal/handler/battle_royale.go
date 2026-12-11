package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Battle Royale in the Coliseum arena (GuildProcess, Server.cpp:6849-6938).
// Three 20-minute rounds during BRHour; it runs only while a reward item is set
// (gameconfig "battleroyal", 0 as shipped; /gm +battleroyal <item>).
//
// Not reproduced: CreateMob copying the cape of player index BrState onto
// summons 219/220 (Server.cpp:3570-3588), which indexes a player by the state.
const (
	battleRoyaleHour = 19 // gameconfig BRHour
	royaleMask       = "??????"

	// Language.txt 246-252, in the table's Windows-1252 bytes.
	royaleStart1   = "Batalha Real est\xe1 iniciando para Nv < 100."
	royaleStart2   = "Batalha Real est\xe1 iniciando para Nv < 200."
	royaleStart3   = "Batalha Real est\xe1 iniciando para qualquer n\xedvel."
	royaleRewarded = "Pr\xeamio do vencedor est\xe1 no altar."
	royaleReady1   = "Batalha Real para Nv < 100 inicia no coliseu em 2min."
	royaleReady2   = "Batalha Real para Nv < 200 incia no coliseu em 2min."
	royaleReady3   = "Batalha Real para qualquer n\xedvel inicia no coliseu em 2min."
)

var (
	royaleReadyArea = areaBox{2580, 1708, 2665, 1765}
	royaleStartArea = areaBox{2580, 1688, 2665, 1765}
	royaleChatArea  = areaBox{896, 1405, 1150, 1538} // chat is also hidden here
	// The closing walls: minutes 7-8 of the round, then from minute 9.
	royaleNarrowWalls = []areaBox{{2608, 1708, 2622, 1711}, {2608, 1739, 2622, 1743}}
	royaleWideWalls   = []areaBox{{2608, 1708, 2622, 1718}, {2608, 1733, 2622, 1743}}
)

// royaleState is BRItem, BrState, BrGrid (round 0-2) and BrMod (minute of the
// round). Loop-only.
type royaleState struct {
	item        int
	state       uint8
	grid, round int
}

// tickBattleRoyale advances at most one step per ProcessMinTimer pass.
func (d *Dispatcher) tickBattleRoyale(w *world.World) {
	r := &d.royale
	if r.item <= 0 {
		return
	}
	now := d.now()
	r.grid, r.round = now.Minute()/20, now.Minute()%20
	if now.Hour() != battleRoyaleHour {
		return
	}
	switch {
	case r.state == 0 && r.round == 0:
		r.state = 1
		d.royaleAnnounce(w, royaleReadyArea, [3]string{royaleReady1, royaleReady2, royaleReady3})
	case r.state == 1 && r.round == 5:
		d.setDoors(w, coliseumDoors[:], world.StateLocked)
		r.state = 2
		d.royaleAnnounce(w, royaleStartArea, [3]string{royaleStart1, royaleStart2, royaleStart3})
	case r.state == 2 && r.round == 13:
		d.dropToGround(w, world.Item{Index: int16(r.item)}, 2621, 1726, int16(w.Rand().Intn(4)))
		r.state = 3
		d.noticeArea(w, royaleStartArea, royaleRewarded)
	}
	if r.state == 3 && r.round >= 14 {
		d.setDoors(w, coliseumDoors[:], world.StateOpen)
		r.state = 0
	}
}

// royaleAnnounce sends the round's notice, expels the levels it bars, redraws
// the view of everyone left in the arena (so names hide) and takes party members
// out of their party.
func (d *Dispatcher) royaleAnnounce(w *world.World, area areaBox, notices [3]string) {
	d.noticeArea(w, area, notices[d.royale.grid])
	if limit := royaleLevelLimit(d.royale.grid); limit > 0 {
		d.clearAreaLevel(w, coliseumArena, limit, coliseumKickLevel)
	}
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if !coliseumArena.contains(e.X, e.Y) {
			return
		}
		d.revealMobsInView(w, s)
		if e.Leader != 0 {
			d.leaveParty(w, s.Conn)
		}
	})
}

// royaleLevelLimit is the first level barred from a round (0 = open to all).
func royaleLevelLimit(grid int) int {
	switch grid {
	case 0:
		return 100
	case 1:
		return 200
	}
	return 0
}

// royaleHides reports whether (x,y) is inside the arena while a round is on.
func (d *Dispatcher) royaleHides(x, y int16) bool {
	return d.royale.state != 0 && coliseumArena.contains(x, y)
}

// royaleCensor overwrites the first six bytes of a public line said in the arena
// or in the second hidden area (_MSG_MessageChat.cpp:165-170).
func (d *Dispatcher) royaleCensor(e *world.Entity, payload []byte) []byte {
	if d.royale.state == 0 || (!coliseumArena.contains(e.X, e.Y) && !royaleChatArea.contains(e.X, e.Y)) {
		return payload
	}
	out := append([]byte(nil), payload...)
	copy(out, royaleMask)
	return out
}

// royaleLevelGuard recalls a player too strong for the round who moves into the
// arena (_MSG_Action.cpp:309-324). It reports whether it did.
func (d *Dispatcher) royaleLevelGuard(w *world.World, s *world.Session, e *world.Entity, x, y int16) bool {
	limit := royaleLevelLimit(d.royale.grid)
	if !d.royaleHides(x, y) || limit == 0 || int(e.Level) < limit || int(e.Level) >= 1000 {
		return false
	}
	d.recall(w, s, e)
	return true
}

// tickRoyaleWalls hurts whoever stands in the closing walls
// (ProcessSecMinTimer.cpp:1680-1700).
// shortcut: the legacy repeats it once per matching online player; a fixed
// 8-second beat is enough until someone measures the arena damage rate.
func (d *Dispatcher) tickRoyaleWalls(w *world.World) {
	r := &d.royale
	if r.state != 2 || r.round < 7 || d.tickCount%8 != 0 {
		return
	}
	walls := royaleNarrowWalls
	if r.round >= 9 {
		walls = royaleWideWalls
	}
	for _, box := range walls {
		w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
			if e.HP <= 0 || !box.contains(e.X, e.Y) {
				return
			}
			duelWallDamage(s, e)
			d.sendSetHpMp(w, s, e)
		})
		body := protocol.EncodeEnvEffect(box.x1, box.y1, box.x2, box.y2, duelWallEffect, 0)
		cx, cy := box.center()
		w.ForEachInViewAt(cx, cy, 0, func(vs *world.Session, _ *world.Entity) {
			w.SendTo(vs, protocol.Header{Type: protocol.MsgEnvEffect, ID: protocol.IDScene}, body)
		})
	}
}
