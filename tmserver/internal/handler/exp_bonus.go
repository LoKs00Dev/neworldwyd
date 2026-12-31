package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

const fairyEquipSlot = 13

func (d *Dispatcher) expBonus(e *world.Entity) int32 {
	return e.AffExpBonus + e.EquipExpBonus
}

func (d *Dispatcher) equipExpBonus(e *world.Entity) int32 {
	var bonus int32
	bonus += fairyExpBonus(e.Equip[fairyEquipSlot].Index)
	for slot := range e.Equip {
		it := e.Equip[slot]
		if it.Empty() {
			continue
		}
		if d.itemGrades[int(it.Index)] == 7 {
			bonus += 2
		}
		if itemGem(it) == 2 {
			bonus += 2
		}
	}
	return bonus
}

// equipDropBonus is the DropBonus half of CMob::GetCurrentScore (CMob.cpp:701-864):
// fairy slot, grade-5 gear and gem-0 (+10..+15) items, +8 each.
func (d *Dispatcher) equipDropBonus(e *world.Entity) int32 {
	bonus := fairyDropBonus(e.Equip[fairyEquipSlot].Index)
	for slot := range e.Equip {
		it := e.Equip[slot]
		if it.Empty() {
			continue
		}
		if d.itemGrades[int(it.Index)] == 5 {
			bonus += 8
		}
		if itemGem(it) == 0 {
			bonus += 8
		}
	}
	return bonus
}

// fairyDropBonus: Fada Azul 3D +32, Fada Vermelha +16 (CMob.cpp:715-724).
// Azul 5D/7D give drop only, by owner request; the legacy gave them 32 EXP.
// Prateada/Dourada are not in the legacy Source; values from itemhelp.dat.
func fairyDropBonus(idx int16) int32 {
	switch idx {
	case 3901, 3904, 3907:
		return 32
	case 3902, 3905, 3908:
		return 16
	case itemFadaPrateada:
		return 32
	case itemFadaDourada:
		return 50
	default:
		return 0
	}
}

func fairyExpBonus(idx int16) int32 {
	switch idx {
	case 3900:
		return 16
	case 3902, 3905, 3908:
		return 32
	case 3903, 3906, 3911, 3912, 3913:
		return 16
	case itemFadaPrateada:
		return 16
	case itemFadaDourada:
		return 18
	default:
		return 0
	}
}

// itemGem is BASE_GetItemGem: the gem index of a +10..+15 item, -1 below +10.
func itemGem(it world.Item) int { return refine.Gem(it) }

// equipForceReflect is the per-slot Grade/gem pass of CMob::GetCurrentScore
// (CMob.cpp:813-860) for the two combat extras, plus the BM reflect skill
// (CMob.cpp:772-773):
//   - Grade 8 item: +20 ReflectDamage. (Grade 6 adds "i == 20" — always 0.)
//   - gem 1 (+10..+15): ForceDamage += (Grade 6 ? 80 : 40) * (refine-9).
//   - gem 3 (+10..+15): ReflectDamage += (Grade 8 ? 80 : 40) * (refine-9).
//   - BM with skill bit 17: ReflectDamage += (Special[3]+1)/6.
//
// The gem 0/2 drop/exp parts live in EquipDropBonus / expBonus. Call after
// e.Special is refreshed.
func (d *Dispatcher) equipForceReflect(e *world.Entity) (force, reflect int32) {
	for slot := range e.Equip {
		it := e.Equip[slot]
		if it.Index <= 0 {
			continue
		}
		grade := d.itemGrades[int(it.Index)]
		if grade == 8 {
			reflect += 20
		}
		isanc := int32(0)
		if lvl := itemSanc(it); lvl >= 10 && lvl <= 15 {
			isanc = int32(lvl - 9)
		}
		switch itemGem(it) {
		case 1:
			mult := int32(40)
			if grade == 6 {
				mult = 80
			}
			force += mult * isanc
		case 3:
			mult := int32(40)
			if grade == 8 {
				mult = 80
			}
			reflect += mult * isanc
		}
	}
	if e.Class == 2 && e.LearnedSkill&(1<<17) != 0 {
		reflect += (int32(e.Special[3]) + 1) / 6
	}
	return force, reflect
}
