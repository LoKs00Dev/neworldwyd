package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Olho Crescente (_MSG_UseItem.cpp:1062-1093): EF_VOLATILE 8, items 481 and
// 525, gives a Mortal a flat 2500 EXP.
const (
	volOlhoCrescente = 8
	olhoCrescenteExp = 2500
)

const msgGetExp = "*** EXP + %d ***" // _NS_GETEXP (473)

// useOlhoCrescente ports the case. Any other tier gets nothing and the legacy
// returns without touching the item; the Go resends the slot the client
// removed. grantDirectExp covers CheckGetLevel, SetCircletSubGod, SendEtc and
// SendEmotion(conn, 14, 3); levelUps also runs DoItemLevel.
func (d *Dispatcher) useOlhoCrescente(w *world.World, s *world.Session, e *world.Entity, src int) {
	if e.ClassMaster != classMasterMortal {
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
		return
	}
	d.sendClientMessage(w, s, fmt.Sprintf(msgGetExp, olhoCrescenteExp))
	d.grantDirectExp(w, s, e, olhoCrescenteExp)
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	d.log.Info("useitem olho_crescente", "conn", s.Conn, "name", e.Name, "level", e.Level)
}
