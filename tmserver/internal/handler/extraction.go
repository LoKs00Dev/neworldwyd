package handler

import "github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"

// Extraction crystals made by combineExtracao. 3021..3026 overwrite effects 1
// and 2 of the item worn in Equip[1..6] (_MSG_UseItem.cpp:5182-5800).
const (
	itemExtractionHelm   = 3021
	itemExtractionBoots  = 3025
	itemExtractionWeapon = 3026

	extractionSanc = 11 // REF_11

	cytheraHelmFirst, cytheraHelmLast = 3500, 3507

	extractionNeedsSanc = "Somente para itens acima de +11." // _DN_SANCREQ
)

// useExtractionCrystal applies an extraction crystal to the matching worn item.
// A crystal up to item level 5 needs a common item of that same level; a higher
// one needs an arch item, or any Cythera for the helm crystal.
func (d *Dispatcher) useExtractionCrystal(w *world.World, s *world.Session, e *world.Entity, src int) {
	crystal := e.Carry[src]
	slot := int(crystal.Index) - itemExtractionHelm + 1
	target := &e.Equip[slot]
	refuse := func() { d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src]) }
	if target.Empty() {
		refuse()
		return
	}
	level := d.itemAbility(crystal, efItemLevel)
	var fits bool
	switch {
	case level <= 5:
		have, mobType := d.itemAbility(*target, efItemLevel), d.itemAbility(*target, efMobType)
		fits = have == level && (have == 0 || have == 5) && (mobType == 0 || mobType == 2)
	case crystal.Index == itemExtractionHelm:
		fits = target.Index >= cytheraHelmFirst && target.Index <= cytheraHelmLast
	default:
		fits = d.itemAbility(*target, efMobType) == 1
	}
	if !fits {
		refuse()
		return
	}
	if itemSanc(*target) != extractionSanc {
		d.sendClientMessage(w, s, extractionNeedsSanc)
		refuse()
		return
	}

	target.Effects[1], target.Effects[2] = crystal.Effects[1], crystal.Effects[2]
	// Only the low-level boots crystal takes the boots' own damage back out
	// (_MSG_UseItem.cpp:5618-5621). The legacy byte wraps below zero; we clamp.
	if crystal.Index == itemExtractionBoots && level <= 5 {
		for i := 1; i <= 2; i++ {
			if target.Effects[i].Effect == efDamage {
				target.Effects[i].Value = addEffectByte(target.Effects[i].Value, -d.itemBaseDamage(*target))
			}
		}
	}
	d.refreshScore(e)
	d.sendScore(w, s, e)
	d.sendSlot(w, s, world.ItemPlaceEquip, slot, *target)
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	d.playUnlockEmote(w, s) // SendEmotion(conn, 14, 3)
}
