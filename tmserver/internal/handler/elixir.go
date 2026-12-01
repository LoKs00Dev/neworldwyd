package handler

import "github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"

// Elixir da Coragem (_MSG_UseItem.cpp:3733-3766): EF_VOLATILE 230 on items 647
// (1 hour) and 3378 (30 days) grants affect 30, the Frango Assado's +2000 mob
// damage, with Value 1.
const (
	volElixirCoragem    = 230
	itemElixirCoragem   = 647
	itemElixirCoragem30 = 3378

	elixirMobDamage = 2000
)

func isElixirCoragem(index int16) bool {
	return index == itemElixirCoragem || index == itemElixirCoragem30
}

// useElixirCoragem ports the case. Its guard reads "Type == 30 && Value !=
// 2000", and Value is a byte, so any affect 30 already running (a Frango or
// another Elixir) refuses it; only a free slot accepts.
func (d *Dispatcher) useElixirCoragem(w *world.World, s *world.Session, e *world.Entity, src int) {
	slot := e.EmptyAffect(world.AffectForceMobDamage)
	if slot < 0 || e.Affect[slot].Type == world.AffectForceMobDamage {
		d.notify(w, s, NoticeCantEatMore)
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
		return
	}
	dur := uint32(affect1H)
	if e.Carry[src].Index == itemElixirCoragem30 {
		dur = affect1D * 30
	}
	e.Affect[slot] = world.Affect{Type: world.AffectForceMobDamage, Value: 1, Level: elixirMobDamage, Time: min(dur, affectTimeCap)}
	d.refreshScore(e)
	d.sendScore(w, s, e)
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	d.sendAffect(w, s, e)
	d.log.Info("useitem elixir_da_coragem", "conn", s.Conn, "name", e.Name, "time", e.Affect[slot].Time)
}
