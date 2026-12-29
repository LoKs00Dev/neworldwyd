package handler

import "github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"

const (
	posOneSlotWeapon  = 64  // nPos of a weapon that only fits the right hand (two-handed)
	posShield         = 128 // nPos of a left-hand-only piece
	uniqueKeepsShield = 46  // nUnique of the two-handers that still allow a shield
)

// canWear is the part of BASE_CanEquip (Basedef.cpp:4968-5022) that is neither the
// slot mask (canEquipSlot) nor the stat requirement (meetsEquipReq): the two
// hands, the class, the EF_MOBTYPE tier and the promoted classes' helmet rule.
func (d *Dispatcher) canWear(e *world.Entity, it world.Item, dst int) bool {
	pos, known := d.itemPos[int(it.Index)]
	if !known || d.itemEffects == nil {
		return true // outside the catalog, as canEquipSlot
	}
	if dst == weaponSlotR || dst == weaponSlotL {
		other := e.Equip[weaponSlotR+weaponSlotL-dst]
		if otherPos := d.itemPos[int(other.Index)]; !other.Empty() && (pos == posOneSlotWeapon || otherPos == posOneSlotWeapon) {
			switch {
			case d.itemUnique[int(it.Index)] == uniqueKeepsShield:
				if otherPos != posShield {
					return false
				}
			case d.itemUnique[int(other.Index)] == uniqueKeepsShield:
				if pos != posShield {
					return false
				}
			default:
				return false
			}
		}
	}
	mortal := e.ClassMaster == classMasterMortal
	// shortcut: the legacy tests promoted classes against MortalFace/10, which
	// tmServer does not keep; add the check for them once it does.
	if mortal && d.itemAbility(it, efClass)>>e.Class&1 == 0 {
		return false
	}
	// ItemList.csv tags the 30-day fairy mortal-only; every tier wears it
	// (user's request; the client's ItemList.bin has no such tag).
	if it.Index == fairy30Days {
		return true
	}
	switch d.itemAbility(it, efMobType) {
	case classMasterArch:
		if mortal {
			return false
		}
	case classMasterMortal:
		if !mortal {
			return false
		}
	case classMasterCelestial:
		if mortal || e.ClassMaster == classMasterArch {
			return false
		}
	}
	if !mortal && dst == 1 && it.Index != itemCrown && (it.Index < 3500 || it.Index > 3507) {
		return false
	}
	return true
}
