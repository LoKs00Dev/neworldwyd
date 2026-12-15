package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

const (
	gateStateClosed = 2 // STATE_CLOSED (Basedef.h:2210)
	itemArmiaGate   = 4143
	mgateItemID     = 45 // "+set mgate" always moves world object 45 (imple.cpp:417)
)

// gmGateUpdate is UpdateItem (Server.cpp:8411) without the ground mask, which
// the legacy never fills: a state change only takes between open and
// closed/locked (BASE_UpdateItem, Basedef.cpp:5948-5960) and resets the relock
// delay. It reports whether the state changed.
func gmGateUpdate(gi *world.GroundItem, state int16) bool {
	cur := gi.State
	closing := cur == world.StateOpen && (state == gateStateClosed || state == world.StateLocked)
	opening := state == world.StateOpen && (cur == gateStateClosed || cur == world.StateLocked)
	if !closing && !opening {
		return false
	}
	gi.State, gi.Delay = state, 0
	return true
}

// gmGateCommand runs the gate commands of "+set" (imple.cpp:267-431). It reports
// whether field was one of them. ival2..ival5 are the numeric arguments.
func (d *Dispatcher) gmGateCommand(w *world.World, s *world.Session, field string, num func(int) int) bool {
	id := num(2)
	say := func(msg string) { d.sendClientMessage(w, s, msg) }
	// multicast sends MSG_CreateItem (or MSG_UpdateItem for an opened gate) to
	// everyone viewing the gate's cell.
	multicast := func(gi *world.GroundItem, update bool) {
		ty, body := protocol.MsgCreateItem, d.createItemBody(gi)
		if update {
			ty = protocol.MsgUpdateItem
			body = (&protocol.MsgUpdateItemBody{ItemID: int32(world.GroundItemIDOffset + gi.ID), State: int32(gi.State)}).Encode()
		}
		if body == nil {
			return
		}
		w.ForEachInViewAt(gi.X, gi.Y, -1, func(vs *world.Session, _ *world.Entity) {
			w.SendTo(vs, protocol.Header{Type: ty, ID: protocol.IDScene}, body)
		})
	}
	armia := func() *world.GroundItem {
		var found *world.GroundItem
		w.ForEachGroundItem(func(gi *world.GroundItem) {
			if found == nil && gi.Item.Index == itemArmiaGate {
				found = gi
			}
		})
		return found
	}
	switch field {
	case "gate": // +set gate <item> <x> <y> <rotate>: create a gate
		gid := w.SeedWorldItem(world.Item{Index: int16(id)}, int16(num(3)), int16(num(4)), world.StateOpen)
		if gid <= 0 {
			return true
		}
		gi := w.GroundItem(gid)
		gi.Rotate = int16(num(5))
		multicast(gi, false)
		say("CREATE GATE")
	case "destroygate": // +set destroygate <id>
		gi := w.GroundItem(id)
		if gi == nil {
			return true
		}
		multicast(gi, false) // the legacy announces it once more, then clears the slot
		w.RemoveGroundItem(id)
		say("DESTROY GATE")
	case "cgate", "ngate": // +set cgate|ngate <id>: lock / close
		gi := w.GroundItem(id)
		if gi == nil {
			return true
		}
		gi.Delay = 0
		if field == "cgate" {
			gmGateUpdate(gi, world.StateLocked)
		} else {
			gmGateUpdate(gi, gateStateClosed)
		}
		multicast(gi, false)
		if field == "cgate" {
			say("CLOSED GATE")
		} else {
			say("NOTHING GATE")
		}
	case "ogate": // +set ogate <id>: open (the delay is 1 only when nothing changed)
		gi := w.GroundItem(id)
		if gi == nil {
			return true
		}
		gi.Delay = 1
		gmGateUpdate(gi, world.StateOpen)
		multicast(gi, true)
		say("OPEN GATE")
	case "closearmia", "openarmia": // the Armia gate (item 4143)
		gi := armia()
		if gi == nil {
			return true
		}
		if field == "closearmia" {
			gmGateUpdate(gi, world.StateLocked)
			say("CLOSED GATE")
		} else {
			gmGateUpdate(gi, world.StateOpen)
			say("OPEN GATE")
		}
		multicast(gi, false)
	case "mgate": // +set mgate <x> <y>: close world object 45 and move it
		gi := w.GroundItem(mgateItemID)
		if gi == nil {
			return true
		}
		gi.Delay = 0
		gmGateUpdate(gi, gateStateClosed)
		gi.X, gi.Y = int16(num(2)), int16(num(3))
		multicast(gi, false)
		say("MOVE GATE")
	default:
		return false
	}
	return true
}
