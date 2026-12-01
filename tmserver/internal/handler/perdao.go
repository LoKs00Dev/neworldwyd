package handler

import "github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"

// volPergaminhoPerdao is the Pergaminho do Perdão's EF_VOLATILE
// (_MSG_UseItem.cpp:3864-3887).
const volPergaminhoPerdao = 203

// usePergaminhoPerdao resets the Chaos Points to the maximum: SetPKPoint(conn,
// 150), i.e. the displayed CP 75, re-broadcasts the player's CreateMob so the
// nick colour updates around them, plays SendEmotion(conn, 14, 3) and consumes
// one unit. The legacy has no gate: it is usable anywhere, at any CP.
func (d *Dispatcher) usePergaminhoPerdao(w *world.World, s *world.Session, e *world.Entity, src int) {
	e.PKPoint = pkPointMax
	d.broadcastPKState(w, s, e)
	d.playUnlockEmote(w, s)
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
	d.log.Info("useitem perdao", "conn", s.Conn, "name", e.Name, "new_cp", int(pkPointMax)-75)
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
