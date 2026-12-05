package handler

import (
	"strings"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// treasureRow is STRUCT_TREASURE: GOLD_DRAGON swaps a source item for one of the
// five targets. The shipped gameconfig.txt rows are all zero, so the table is
// only filled by +trsource/+trtarget/+trrate.
//
// shortcut: lives until restart (the legacy rewrites gameconfig.txt); persist it
// if the exchange is ever used for real.
type treasureRow struct {
	source int
	rate   [5]int // cumulative thresholds out of 1000
	target [5]world.Item
}

const msgNextChance = "Tente mais tarde." // _NN_Next_Chance (200)

// goldDragonTreasure is the g_pTreasure exchange (_MSG_Quest.cpp:1479-1543). It
// reports whether the NPC is done.
func (d *Dispatcher) goldDragonTreasure(w *world.World, s *world.Session, e, npc *world.Entity) bool {
	for i := range d.treasure {
		row := &d.treasure[i]
		if row.source <= 0 {
			continue
		}
		for x := range activeCarryLimit(e) {
			if int(e.Carry[x].Index) != row.source {
				continue
			}
			d.log.Info("treasure source", "conn", s.Conn, "name", e.Name, "item", e.Carry[x])
			e.Carry[x] = world.Item{}
			d.sendSlot(w, s, world.ItemPlaceCarry, x, e.Carry[x])
			roll := w.Rand().Rand() % 1000
			var won world.Item
			// The legacy reads the second threshold with the carry slot as row
			// index (out of bounds); every threshold here comes from this row.
			for k, limit := range row.rate {
				if roll < limit {
					won = row.target[k]
					break
				}
			}
			if won.Index == 0 {
				d.sendNPCChatText(w, s, npc.ID, msgNextChance)
			} else {
				e.Carry[x] = won // the slot just freed
				d.sendSlot(w, s, world.ItemPlaceCarry, x, won)
				d.log.Info("treasure won", "conn", s.Conn, "name", e.Name, "item", won)
				d.sendNPCChatText(w, s, npc.ID, msgCongratulations)
			}
			w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
			return true
		}
	}
	return false
}

// gmTreasure is +trsource <1-8> <item>, +trtarget <1-8> <1-5> <item> [ef1 v1 ef2 v2]
// and +trrate <1-8> <1-5> <rate> (imple.cpp:857-920).
func (d *Dispatcher) gmTreasure(w *world.World, s *world.Session, cmd string, num func(int) int) {
	row := num(1) - 1
	if row < 0 || row >= len(d.treasure) {
		d.sendClientMessage(w, s, "err: +"+cmd+" (1-8) ...")
		return
	}
	r := &d.treasure[row]
	if cmd == "trsource" {
		r.source = num(2)
	} else {
		k := num(2) - 1
		if k < 0 || k >= len(r.target) {
			d.sendClientMessage(w, s, "err: +"+cmd+" (1-8) (1-5) ...")
			return
		}
		if cmd == "trrate" {
			r.rate[k] = num(3)
		} else {
			id := num(3)
			if id < 0 || id >= world.MaxItem {
				return
			}
			it := world.Item{Index: int16(id)}
			for i := range 2 {
				it.Effects[i] = world.Effect{Effect: uint8(num(4 + 2*i)), Value: uint8(num(5 + 2*i))}
			}
			r.target[k] = it
		}
	}
	d.sendClientMessage(w, s, "+"+cmd+" success")
}

// gmCreate is +create <file>: CreateMob from the content tree's boss directory
// at the GM (imple.cpp:675). The mob does not respawn.
func (d *Dispatcher) gmCreate(w *world.World, s *world.Session, e *world.Entity, name string) {
	tmpl := d.cfg.BossMobs[strings.ToLower(name)]
	if tmpl == nil {
		d.sendClientMessage(w, s, "No monster file in boss directory")
		return
	}
	id := w.SpawnMob(tmpl, e.X, e.Y)
	mob := w.Entity(id)
	if mob == nil {
		d.sendClientMessage(w, s, "No empty mob")
		return
	}
	mob.NoRespawn = true
	d.revealSpawned(w, []int{id})
	d.log.Info("gm create", "account", s.AccountName, "mob", name, "id", id)
	d.sendClientMessage(w, s, "Create mob success")
}

// gmSaveAll is +saveall (SaveAll, imple.cpp:34).
func (d *Dispatcher) gmSaveAll(w *world.World, s *world.Session) {
	w.ForEachPlayer(func(ps *world.Session, _ *world.Entity) { w.SaveCharacterAsync(ps) })
	d.sendClientMessage(w, s, "SAVEALL")
}
