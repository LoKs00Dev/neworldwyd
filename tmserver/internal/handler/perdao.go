package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// volPergaminhoPerdao is the Pergaminho do Perdão's EF_VOLATILE
// (_MSG_UseItem.cpp:3864-3887).
const volPergaminhoPerdao = 203

// usePergaminhoPerdao resets the Chaos Points to the maximum: SetPKPoint(conn,
// 150), i.e. the displayed CP 75, re-broadcasts the player's CreateMob so the
// nick colour updates around them, plays SendEmotion(conn, 14, 3) and consumes
// one unit. The legacy has no gate: it is usable anywhere, at any CP.
func (d *Dispatcher) usePergaminhoPerdao(w *world.World, s *world.Session, e *world.Entity, src int) {
	d.applyPerdao(w, s, e)
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
	d.log.Info("useitem perdao", "conn", s.Conn, "name", e.Name, "new_cp", int(pkPointMax)-75)
}

// perdaoMortalLevel is the stored level (displayed 35) where a Mortal gets the
// Perdão effect for free. Server rule requested by the user (12/12), not legacy.
const perdaoMortalLevel = 34

// mortalPKPointTarget is the Chaos Points a Mortal has at stored level lvl on the
// way to the Perdão maximum: neutral 75 at level 0, linear, 150 at
// perdaoMortalLevel.
func mortalPKPointTarget(lvl int32) uint8 {
	lvl = min(max(lvl, 0), perdaoMortalLevel)
	return pkPointNeutral + uint8(int32(pkPointMax-pkPointNeutral)*lvl/perdaoMortalLevel)
}

// rampMortalPKPoint lifts a Mortal's Chaos Points to this level's step of the
// ramp (never lowers them) and repaints the nick. Runs after the legacy +1/level
// payback (grantLevelUpPKPoint). Server rule requested by the user (12/12).
func (d *Dispatcher) rampMortalPKPoint(w *world.World, s *world.Session, e *world.Entity) {
	want := mortalPKPointTarget(e.Level)
	if e.PKPoint >= want {
		return
	}
	e.PKPoint = want
	if s == nil {
		return
	}
	// Silent by request: no chat notice, only the nick repaint.
	if !pkGuilty(e) {
		d.broadcastPKState(w, s, e)
	}
}

// applyPerdao is the Perdão effect without the item: CP to the maximum, the nick
// recolored for everyone in view and the 14/3 emote (_MSG_UseItem.cpp:3864-3887).
func (d *Dispatcher) applyPerdao(w *world.World, s *world.Session, e *world.Entity) {
	e.PKPoint = pkPointMax
	if s == nil {
		return
	}
	d.broadcastPKState(w, s, e)
	d.playUnlockEmote(w, s)
}

// Fogos de Artifício (_MSG_UseItem.cpp:1710-1723): EF_VOLATILE 19 plays the
// firework motion SendEmotion(conn, 100, rand()%5) and consumes one unit.
const (
	volFogos       = 19
	fogosMotion    = 100
	fogosParmRange = 5
)

func (d *Dispatcher) useFogos(w *world.World, s *world.Session, e *world.Entity, src int) {
	d.sendRefineMotion(w, s, e.ID, fogosMotion, w.Rand().Intn(fogosParmRange))
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
}

// setGuildDisable is /guildon and /guildoff (_MSG_MessageChat.cpp:38-62): on a real
// change it flips the flag, pushes the score and signals the own client
// (_MSG_GuildDisable). The CreateMob re-broadcast is ours: the legacy leaves
// observers with the old guild until the next CreateMob, which keeps a hidden
// guildmate unattackable on their screen.
func (d *Dispatcher) setGuildDisable(w *world.World, s *world.Session, e *world.Entity, hide bool) {
	if s.GuildDisable == hide {
		return
	}
	s.GuildDisable = hide
	e.GuildHidden = hide
	d.sendScore(w, s, e)
	parm := int32(0)
	if hide {
		parm = 1
	}
	w.SendTo(s, protocol.Header{Type: protocol.MsgGuildDisable, ID: protocol.IDScene}, protocol.EncodeStandardParm(parm))
	d.broadcastPKState(w, s, e)
}
