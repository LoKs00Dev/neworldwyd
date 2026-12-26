package handler

import (
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

const (
	itemWandererBag = 3467

	baseCarrySlots      = 30
	wandererBagSlots    = 15
	maxUnlockedCarry    = 60
	wandererBagSlot1    = 60
	wandererBagSlot2    = 61
	wandererBagDuration = 30 * 24 * time.Hour
)

func activeCarryLimit(e *world.Entity) int {
	if e == nil {
		return 0
	}
	return carryLimit(e.Carry[:])
}

func carryLimit(items []world.Item) int {
	limit := baseCarrySlots
	if len(items) > wandererBagSlot1 && items[wandererBagSlot1].Index == itemWandererBag {
		limit += wandererBagSlots
	}
	if len(items) > wandererBagSlot2 && items[wandererBagSlot2].Index == itemWandererBag {
		limit += wandererBagSlots
	}
	if limit > maxUnlockedCarry {
		return maxUnlockedCarry
	}
	return limit
}

func carrySlotAccessible(e *world.Entity, slot int) bool {
	return slot >= 0 && slot < activeCarryLimit(e)
}

func firstEmptyCarrySlot(items []world.Item, limit int) int {
	if limit > len(items) {
		limit = len(items)
	}
	for i := 0; i < limit; i++ {
		if items[i].Empty() {
			return i
		}
	}
	return -1
}

func firstEmptyAccessibleCarry(e *world.Entity) int {
	return firstEmptyCarrySlot(e.Carry[:], activeCarryLimit(e))
}

func freeAccessibleCarry(e *world.Entity) int {
	limit := activeCarryLimit(e)
	n := 0
	for i := 0; i < limit; i++ {
		if e.Carry[i].Empty() {
			n++
		}
	}
	return n
}

// sendCarry ports SendCarry (SendFunc.cpp:1642-1667).
func (d *Dispatcher) sendCarry(w *world.World, s *world.Session, e *world.Entity) {
	var carry [world.MaxCarry]protocol.SelItem
	for i := range e.Carry {
		carry[i] = itemToSel(e.Carry[i])
	}
	w.Send(s, protocol.MsgUpdateCarry, protocol.EncodeUpdateCarryBody(carry, e.Coin))
}

func (d *Dispatcher) useWandererBag(w *world.World, s *world.Session, e *world.Entity, src int) {
	if e.Carry[wandererBagSlot1].Index == itemWandererBag && e.Carry[wandererBagSlot2].Index == itemWandererBag {
		d.notify(w, s, NoticeMaxBag)
		return
	}

	marker := wandererBagSlot1
	if e.Carry[marker].Index == itemWandererBag {
		marker = wandererBagSlot2
	}
	expires := time.Now().Add(wandererBagDuration)
	e.Carry[marker] = world.Item{
		Index:     itemWandererBag,
		Effects:   itemDateEffects(expires),
		ExpiresAt: expires.Unix(),
	}
	consumeOneItem(&e.Carry[src])

	d.sendSlot(w, s, world.ItemPlaceCarry, marker, e.Carry[marker])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	d.sendScore(w, s, e)
	d.sendEtc(w, s, e)
	d.sendCarry(w, s, e)
	d.sendClientMessage(w, s, "Bolsa do Andarilho ativa at\xe9 "+expires.In(time.Local).Format("02/01/2006 15:04 MST"))
	d.log.Info("wanderer bag activated", "conn", s.Conn, "name", e.Name, "slot", marker, "expires", expires.Unix())
}

// Item date effects (ItemEffect.h:160-164).
const (
	efWDay   = 106
	efYear   = 109
	efWMonth = 110
)

// itemDateEffects is BASE_SetItemDate (Basedef.cpp:7387): day, month (1..12)
// and year-2000 in the three effect slots, which is what the client shows as
// the item's validity. The legacy derives them with month-length arithmetic
// that can land on the wrong day; here they come from the real expiry, which
// stays authoritative in ExpiresAt (the effects carry no hour).
func itemDateEffects(t time.Time) [3]world.Effect {
	t = t.In(time.Local)
	return [3]world.Effect{
		{Effect: efWDay, Value: uint8(t.Day())},
		{Effect: efWMonth, Value: uint8(t.Month())},
		{Effect: efYear, Value: uint8(t.Year() - 2000)},
	}
}

func (d *Dispatcher) expireWandererBags(w *world.World, s *world.Session, e *world.Entity, now int64) {
	changed := false
	for _, slot := range []int{wandererBagSlot1, wandererBagSlot2} {
		it := e.Carry[slot]
		if it.Index != itemWandererBag || it.ExpiresAt == 0 {
			continue
		}
		if now < it.ExpiresAt {
			// Bags activated before the date effects existed show no validity
			// on the client; stamp them from the stored expiry once.
			if it.Effects[0].Effect != efWDay {
				e.Carry[slot].Effects = itemDateEffects(time.Unix(it.ExpiresAt, 0))
				d.sendSlot(w, s, world.ItemPlaceCarry, slot, e.Carry[slot])
			}
			continue
		}
		e.Carry[slot] = world.Item{}
		d.sendSlot(w, s, world.ItemPlaceCarry, slot, e.Carry[slot])
		changed = true
	}
	if changed {
		d.sendCarry(w, s, e)
	}
}
