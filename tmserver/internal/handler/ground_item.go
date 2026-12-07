package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// itemCityFlag is the guild flag standing in each city (InitItem.csv). The client
// draws index 3145+Victory with the owning guild's mark (GetFunc.cpp:1341-1354).
const itemCityFlag = 3145

// Wire constants of GetCreateItem (GetFunc.cpp:1321).
const (
	createItemStateClosed       = 2  // STATE_CLOSED: the flag is always sent closed
	createItemHeight      uint8 = 52 // the legacy char -204, truncated to one byte
)

// Floor item timers.
const (
	groundItemDecay    = 90   // pItem.Delay at CreateItem: decay passes (seconds)
	itemNeverDecays    = 1727 // skipped by ProcessDecayItem
	minTimerTickPeriod = 12   // ProcessMinTimer runs every 12 s (TIMER_MIN 12000, Server.cpp:4087)
)

// Gate timers (InitItem.csv order = ground id - 1).
const (
	gateRelockFirstID = 18 // the minute relock starts at InitItem row 17
	gateMaxTimedKey   = 14 // EF_KEYID 1-14 lock at boot and relock; 15+ are event gates
)

// coliseumDoors are opened at boot (SetColoseumDoor(1), Server.cpp:8001);
// arenaDoors are the guild-war doors 3*zone+j+1, Noatum excluded (SetArenaDoor).
var (
	// InitItem.csv lines 13-14 (ids 13 and 14, the two item-472 windows at x=2603).
	// The legacy SetColoseumDoor addresses pItem[12] and pItem[13], which here is a
	// guild-war door and only the upper window, so the lower one never reopened.
	coliseumDoors = [...]int{13, 14}
	arenaDoors    = [...]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
)

// itemQuestScroll is Pergaminho_de_Quest.
const itemQuestScroll = 5700

// createItemBody builds the MSG_CreateItem body for a world object (GetCreateItem,
// GetFunc.cpp:1321), or nil for a city flag outside any city.
func (d *Dispatcher) createItemBody(gi *world.GroundItem) []byte {
	data := protocol.CreateItemData{
		GridX: uint16(gi.X), GridY: uint16(gi.Y),
		ItemID: uint16(world.GroundItemIDOffset + gi.ID),
		Item:   itemToSel(gi.Item), Rotate: uint8(gi.Rotate),
		State: uint8(gi.State), Height: createItemHeight,
	}
	if gi.Item.Index == itemCityFlag {
		zone := world.Village(gi.X, gi.Y)
		if zone < 0 || zone >= len(d.guildZones) {
			return nil
		}
		z := d.guildZones[zone]
		guild := int(z.ChargeGuild) + d.serverIndex<<12
		data.Item.Index = uint16(itemCityFlag + int(z.Victory))
		data.Item.Eff[0] = [2]uint8{56, uint8(guild >> 8)}
		data.Item.Eff[1] = [2]uint8{57, uint8(z.ChargeGuild)}
		data.State = createItemStateClosed
	}
	// Pergaminho_de_Quest keeps the default height (GetFunc.cpp:1355).
	if data.State == world.StateOpen && gi.Item.Index != itemQuestScroll {
		data.Height = 0
		if d.heights != nil {
			// shortcut: the legacy sends the height left by the last gate-mask cell;
			// the ground under the object matches it unless the mask edge differs.
			data.Height = d.heights.At(int(gi.X), int(gi.Y))
		}
	}
	return protocol.EncodeCreateItemBody(data)
}

// InitGates applies the boot gate states after the world objects are seeded:
// key gates lock (Server.cpp:7961-7985), then the coliseum doors reopen
// (Server.cpp:8001). Boot-only, before Serve.
func (d *Dispatcher) InitGates(w *world.World) {
	w.ForEachGroundItem(func(gi *world.GroundItem) {
		if k := d.itemAbility(gi.Item, efKeyID); gi.Static && k > 0 && k <= gateMaxTimedKey {
			gi.State = world.StateLocked
		}
	})
	for _, id := range coliseumDoors {
		if gi := w.GroundItem(id); gi != nil && gi.Static {
			gi.State = world.StateOpen
		}
	}
}

// relockGates is the "Close Gates" block of ProcessMinTimer
// (ProcessSecMinTimer.cpp:2650-2710): an open key gate from row 17 on is locked
// again on the second pass it is seen open. Loop-only.
func (d *Dispatcher) relockGates(w *world.World) {
	w.ForEachGroundItem(func(gi *world.GroundItem) {
		if !gi.Static || gi.ID < gateRelockFirstID || gi.State != world.StateOpen {
			return
		}
		if k := d.itemAbility(gi.Item, efKeyID); k == 0 || k > gateMaxTimedKey {
			return
		}
		if gi.Delay == 0 {
			gi.Delay = 1
			return
		}
		d.setGateState(w, gi, world.StateLocked)
	})
}

// dropToGround puts item on the floor and shows it to everyone viewing the cell
// (CreateItem, Server.cpp:8049-8100), returning the ground id or -1 when the floor
// is full. It decays after groundItemDecay passes. Loop-only.
func (d *Dispatcher) dropToGround(w *world.World, item world.Item, x, y, rotate int16) int {
	x, y, ok := d.emptyItemCell(w, x, y)
	if !ok {
		return -1
	}
	id := w.CreateGroundItem(item, x, y)
	if id < 0 {
		return -1
	}
	gi := w.GroundItem(id)
	gi.Rotate, gi.Delay = rotate, groundItemDecay
	body := d.createItemBody(gi)
	body[16] = 0 // the creation multicast leaves Height 0; only a later view entry sends the ground height
	w.ForEachInViewAt(x, y, -1, func(s *world.Session, _ *world.Entity) {
		w.SendTo(s, protocol.Header{Type: protocol.MsgCreateItem, ID: protocol.IDScene}, body)
	})
	return id
}

// heightWall marks a cell no item may rest on (pHeightGrid 127).
const heightWall = 127

// emptyItemCell is GetEmptyItemGrid (GetFunc.cpp:2002): the cell itself when it
// is free, else the first free cell of the 3x3 around it, row by row. Free means
// no dropped item and not a wall. Seeded objects are off the item grid, so they
// do not block a cell (the legacy indexes them there).
func (d *Dispatcher) emptyItemCell(w *world.World, x, y int16) (int16, int16, bool) {
	free := func(x, y int16) bool {
		if x < 0 || y < 0 || int(x) >= w.GridDim() || int(y) >= w.GridDim() || w.GroundItemAt(x, y) != nil {
			return false
		}
		return d.heights == nil || d.heights.At(int(x), int(y)) != heightWall
	}
	if free(x, y) {
		return x, y, true
	}
	for cy := y - 1; cy <= y+1; cy++ {
		for cx := x - 1; cx <= x+1; cx++ {
			if free(cx, cy) {
				return cx, cy, true
			}
		}
	}
	return 0, 0, false
}

// removeFromGround takes a floor item away and sends MSG_DecayItem to everyone
// viewing its cell (_MSG_GetItem.cpp:247, ProcessDecayItem). Loop-only.
func (d *Dispatcher) removeFromGround(w *world.World, gi *world.GroundItem) {
	x, y, id := gi.X, gi.Y, gi.ID
	w.RemoveGroundItem(id)
	body := uint32Payload(uint32(world.GroundItemIDOffset + id))
	w.ForEachInViewAt(x, y, -1, func(s *world.Session, _ *world.Entity) {
		w.SendTo(s, protocol.Header{Type: protocol.MsgDecayItem, ID: protocol.IDScene}, body)
	})
}

// decayGroundItems is ProcessDecayItem (Server.cpp:9292), run once a second: a
// dropped item loses one pass of Delay and leaves the floor when none are left.
// Item 1727 and the seeded world objects never decay. The legacy clears the
// wrong grid cell (x and y swapped); here the item's own cell is freed. Loop-only.
func (d *Dispatcher) decayGroundItems(w *world.World) {
	w.ForEachGroundItem(func(gi *world.GroundItem) {
		if gi.Static || gi.Mode == 0 || gi.Item.Index == itemNeverDecays {
			return
		}
		if gi.Delay >= 1 {
			gi.Delay--
			return
		}
		d.removeFromGround(w, gi)
	})
}

// setDoors opens or locks a fixed set of doors (SetArenaDoor :6563,
// SetColoseumDoor :6443, SetColoseumDoor2 :6491). Loop-only.
func (d *Dispatcher) setDoors(w *world.World, ids []int, state int16) {
	for _, id := range ids {
		if gi := w.GroundItem(id); gi != nil && gi.Static {
			d.setGateState(w, gi, state)
		}
	}
}

// setGateState changes a gate and tells the players in view: an opened gate
// gets MSG_UpdateItem, a closed or locked one a fresh MSG_CreateItem (the
// SetXxxDoor helpers, Server.cpp:6443-6660). No-op when the state is unchanged.
func (d *Dispatcher) setGateState(w *world.World, gi *world.GroundItem, state int16) {
	if gi.State == state {
		return
	}
	gi.State, gi.Delay = state, 0
	ty, body := protocol.MsgCreateItem, d.createItemBody(gi)
	if state == world.StateOpen {
		ty = protocol.MsgUpdateItem
		body = (&protocol.MsgUpdateItemBody{ItemID: int32(world.GroundItemIDOffset + gi.ID), State: int32(state)}).Encode()
	}
	if body == nil {
		return
	}
	w.ForEachInViewAt(gi.X, gi.Y, -1, func(s *world.Session, _ *world.Entity) {
		w.SendTo(s, protocol.Header{Type: ty, ID: protocol.IDScene}, body)
	})
}

// itemViewDelta sends the world objects that entered the player's view as
// MSG_CreateItem and the ones that left it as MSG_DecayItem, after a move from
// (oldX,oldY) (SendFunc.cpp:710-725, 835-880). wasPlaced false means the player
// just entered the world: every object in view is sent. Loop-only.
func (d *Dispatcher) itemViewDelta(w *world.World, s *world.Session, oldX, oldY int16, wasPlaced bool) {
	e := w.Entity(s.Conn)
	if e == nil {
		return
	}
	w.ForEachGroundItem(func(gi *world.GroundItem) {
		inOld := wasPlaced && chebyshev(oldX, oldY, gi.X, gi.Y) <= world.ViewRange
		inNew := chebyshev(e.X, e.Y, gi.X, gi.Y) <= world.ViewRange
		if inOld == inNew {
			return
		}
		body := d.createItemBody(gi)
		if body == nil {
			return // a flag outside the cities is never sent, so never removed
		}
		if inNew {
			w.SendTo(s, protocol.Header{Type: protocol.MsgCreateItem, ID: protocol.IDScene}, body)
			return
		}
		w.SendTo(s, protocol.Header{Type: protocol.MsgDecayItem, ID: protocol.IDScene},
			uint32Payload(uint32(world.GroundItemIDOffset+gi.ID)))
	})
}
