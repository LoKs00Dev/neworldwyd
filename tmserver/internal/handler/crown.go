package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Crown (747) and kingdom dragon (3993 = clan 8, 3994 = clan 7) items belong to
// the leader of the guild that owns Noatum (ClearCrown, Server.cpp:808-990).
const (
	itemCrown      = 747
	itemDragonRed  = 3993
	itemDragonBlue = 3994
	efCrownGrade   = 43 // the crown carries effect 43 = 9
)

func isCrownItem(idx int16) bool {
	return idx == itemCrown || idx == itemDragonRed || idx == itemDragonBlue
}

// clearCrown is ClearCrown: the Noatum owner's leader keeps (or is given) the
// crown and the dragon of their kingdom, with a dragon of the other kingdom
// converted; everyone else loses every crown/dragon in equip, carry and cargo.
// Runs at login, when the altar changes the owner and for the ex-leader on
// /handover.
func (d *Dispatcher) clearCrown(w *world.World, s *world.Session, e *world.Entity) {
	if s == nil || e == nil || s.Mode != world.UserPlay {
		return
	}
	owner := d.guildZones[guildNoatum].ChargeGuild
	isCrownGuild := e.Guild != 0 && owner != 0 && owner == e.Guild && e.GuildLevel == guildLeaderLevel
	cargo := w.Cargo(s.AccountID)
	cargoDirty, carryDirty := false, false

	// fix handles one slot; it reports whether the slot holds a crown / dragon.
	type slot struct {
		it    *world.Item
		place int
		pos   int
	}
	var slots []slot
	for i := range e.Equip {
		slots = append(slots, slot{&e.Equip[i], world.ItemPlaceEquip, i})
	}
	for i := range e.Carry {
		slots = append(slots, slot{&e.Carry[i], world.ItemPlaceCarry, i})
	}
	if cargo != nil {
		for i := range cargo.Items {
			slots = append(slots, slot{&cargo.Items[i], world.ItemPlaceCargo, i})
		}
	}

	haveCrown, haveDragon := false, false
	for _, sl := range slots {
		if !isCrownItem(sl.it.Index) {
			continue
		}
		changed := false
		if isCrownGuild {
			if sl.it.Index == itemCrown {
				haveCrown = true
			} else {
				haveDragon = true
				switch {
				case sl.it.Index == itemDragonRed && e.Clan == 7:
					sl.it.Index, changed = itemDragonBlue, true
				case sl.it.Index == itemDragonBlue && e.Clan == 8:
					sl.it.Index, changed = itemDragonRed, true
				}
			}
		} else {
			*sl.it, changed = world.Item{}, true
		}
		if !changed {
			continue
		}
		d.log.Info("crown", "conn", s.Conn, "name", e.Name, "guild", e.Guild, "level", e.GuildLevel, "charge", owner)
		d.sendSlot(w, s, sl.place, sl.pos, *sl.it)
		if sl.place == world.ItemPlaceCargo {
			cargoDirty = true
		} else {
			carryDirty = true
		}
	}

	if isCrownGuild {
		if !haveCrown {
			d.newbiePutItem(w, s, e, world.Item{Index: itemCrown, Effects: [3]world.Effect{{Effect: efCrownGrade, Value: 9}}})
			carryDirty = true
		}
		if !haveDragon {
			switch e.Clan {
			case 8:
				d.newbiePutItem(w, s, e, world.Item{Index: itemDragonRed})
				carryDirty = true
			case 7:
				d.newbiePutItem(w, s, e, world.Item{Index: itemDragonBlue})
				carryDirty = true
			}
		}
	}
	if cargoDirty {
		w.SaveCargoThen(s, func(*world.World, *world.Session) {})
	}
	if carryDirty {
		w.SaveCharacterAsync(s)
	}
}
