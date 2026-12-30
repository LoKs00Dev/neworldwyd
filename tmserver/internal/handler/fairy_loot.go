package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

const (
	fairy30Days = 3913
	// commonGearPos are the nPos bits of helm, armor, pants, gloves, boots,
	// weapon and shield: jewels, stones, mounts and fairies are never sold.
	commonGearPos = 0xFE
	firstAncient  = 5 // EF_GRADE5 and up
)

// fairyStacks is g_pFairyAmounts (CMob.cpp:1281-1296).
func fairyStacks(index int16) bool {
	switch index {
	case 412, 413, 419, 420, 4019, 4020:
		return true
	}
	return index >= 4024 && index <= 4028 || index >= itemQuestRewardBase && index <= itemQuestRewardLast
}

// fairyLoot applies a blue fairy or the Fada Dourada to a mob drop (user's rule, the legacy
// Source only lists what stacks). It reports true when the item was sold or
// stacked whole; whatever is left in it goes to the bag as usual.
func (d *Dispatcher) fairyLoot(w *world.World, s *world.Session, e *world.Entity, it *world.Item) bool {
	if s == nil {
		return false
	}
	switch e.Equip[fairyEquipSlot].Index {
	case 3901, 3904, 3907, itemFadaDourada:
	default:
		return false
	}
	if fairyStacks(it.Index) {
		for slot := range e.Carry {
			dst := &e.Carry[slot]
			if !carrySlotAccessible(e, slot) || dst.Index != it.Index {
				continue
			}
			before := *dst
			tryMergeItemStacks(it, dst)
			if *dst != before {
				d.sendSlot(w, s, world.ItemPlaceCarry, slot, *dst)
			}
			if it.Empty() {
				return true
			}
		}
		return false
	}
	index := int(it.Index)
	pos := d.itemPos[index]
	price := sellPrice(d.itemPrices[index])
	if pos <= 0 || pos&^commonGearPos != 0 || price <= 0 || d.itemVolatiles[index] != 0 ||
		d.itemGrades[index] >= firstAncient || refine.Level(*it) > 0 ||
		int64(e.Coin)+int64(price) > coinCap {
		return false
	}
	e.Coin += price
	d.log.Info("fairy sold drop", "conn", s.Conn, "item", it.Index, "effects", it.Effects, "gain", price)
	d.sendEtc(w, s, e)
	return true
}
