package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// The visible warehouse is a 9x14 grid (CARGOGRIDX/Y, Basedef.h:150-151); the
// two slots after it are an overflow the client cannot show.
const (
	cargoGridW = 9
	cargoGridH = 14
)

// itemShape is the width and height of an EF_GRID value (g_pItemGrid,
// Basedef.cpp:124-175): 0..3 are one column, 4..7 two, one to four rows tall.
func itemShape(grid int) (int, int) {
	grid &= 7
	return 1 + grid/4, 1 + grid%4
}

// cargoFits reports whether it can be anchored at slot dst (BASE_CanCargo,
// Basedef.cpp:5136-5196). Divergence: the legacy indexes the destination rows by
// the grid height instead of its width, which would let items overlap.
func (d *Dispatcher) cargoFits(items *[world.MaxCargo]world.Item, it world.Item, dst int) bool {
	var used [cargoGridW * cargoGridH]bool
	for i, other := range items[:len(used)] {
		if other.Empty() {
			continue
		}
		wd, ht := itemShape(d.itemGrids[int(other.Index)])
		for y := i / cargoGridW; y < min(i/cargoGridW+ht, cargoGridH); y++ {
			for x := i % cargoGridW; x < min(i%cargoGridW+wd, cargoGridW); x++ {
				used[y*cargoGridW+x] = true
			}
		}
	}
	wd, ht := itemShape(d.itemGrids[int(it.Index)])
	dx, dy := dst%cargoGridW, dst/cargoGridW
	if dx+wd > cargoGridW || dy+ht > cargoGridH {
		return false
	}
	for y := dy; y < dy+ht; y++ {
		for x := dx; x < dx+wd; x++ {
			if used[y*cargoGridW+x] {
				return false
			}
		}
	}
	return true
}

// rescueCargoOverflow moves the items held in the two overflow slots into free
// grid cells and returns the destination slots (_MSG_TradingItem.cpp:428-470).
func (d *Dispatcher) rescueCargoOverflow(items *[world.MaxCargo]world.Item) []int {
	const first, second = world.MaxCargo - 2, world.MaxCargo - 1
	var moved []int
	for dst := range cargoGridW * cargoGridH {
		src := first
		if items[src].Empty() {
			src = second
		}
		if items[src].Empty() {
			break
		}
		if d.cargoFits(items, items[src], dst) {
			items[dst], items[src] = items[src], world.Item{}
			moved = append(moved, dst)
		}
	}
	return moved
}

// sendRescuedCargo rescues the overflow slots and refreshes the filled cells.
func (d *Dispatcher) sendRescuedCargo(w *world.World, s *world.Session) {
	cargo := w.Cargo(s.AccountID)
	if cargo == nil {
		return
	}
	for _, slot := range d.rescueCargoOverflow(&cargo.Items) {
		w.Send(s, protocol.MsgSendItem, protocol.EncodeSendItemBody(world.ItemPlaceCargo, slot, itemToSel(cargo.Items[slot])))
	}
}

// normalizeWeaponDamage turns EF_DAMAGEADD and EF_DAMAGE2 on a weapon into
// plain EF_DAMAGE, as the legacy does on every load (ProcessDBMessage.cpp:438,
// :696). The change is saved with the item.
func (d *Dispatcher) normalizeWeaponDamage(items []world.Item) {
	for i := range items {
		if pos := d.itemPos[int(items[i].Index)]; pos != nPosWeapon1 && pos != nPosWeapon2 {
			continue
		}
		for k := range items[i].Effects {
			if e := items[i].Effects[k].Effect; e == efDamageAdd || e == efDamage2 {
				items[i].Effects[k].Effect = efDamage
			}
		}
	}
}

// The event items +set evdelete wipes (ProcessDBMessage.cpp:450-456, :730-736).
const eventItemFirst, eventItemLast = 470, 500

func deleteEventItems(items []world.Item) {
	for i := range items {
		if items[i].Index >= eventItemFirst && items[i].Index <= eventItemLast {
			items[i] = world.Item{}
		}
	}
}
