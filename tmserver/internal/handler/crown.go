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

// noTradeEffect makes the crown/dragon untradeable (trade.go, autotrade.go).
var noTradeEffect = world.Effect{Effect: efNoTrade, Value: 1}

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
	owner := d.guildZones[guildNoatum].ChargeGuild // logged only
	// Extension requested by the owner (not in the legacy): the leader of a guild
	// that holds ANY city (Armia, Erion, Azran, Noatum) wears the crown, and only
	// the holders of Armia (zone 0) or Noatum get the dragon. Both are no-trade.
	isLeader := e.Guild != 0 && e.GuildLevel == guildLeaderLevel
	crownGuild, dragonGuild := false, false
	for zone := range d.guildZones {
		if isLeader && d.guildZones[zone].ChargeGuild == e.Guild {
			crownGuild = true
			dragonGuild = dragonGuild || zone == 0 || zone == guildNoatum
		}
	}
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
		switch {
		case sl.it.Index == itemCrown && crownGuild:
			haveCrown = true
		case sl.it.Index != itemCrown && dragonGuild:
			haveDragon = true
			switch {
			case sl.it.Index == itemDragonRed && e.Clan == 7:
				sl.it.Index, changed = itemDragonBlue, true
			case sl.it.Index == itemDragonBlue && e.Clan == 8:
				sl.it.Index, changed = itemDragonRed, true
			}
		default:
			*sl.it, changed = world.Item{}, true
		}
		if sl.it.Index != 0 && sl.it.Effects[1].Effect == 0 {
			sl.it.Effects[1] = noTradeEffect
			changed = true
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

	if crownGuild && !haveCrown {
		d.newbiePutItem(w, s, e, world.Item{Index: itemCrown, Effects: [3]world.Effect{{Effect: efCrownGrade, Value: 9}, noTradeEffect}})
		carryDirty = true
	}
	if dragonGuild && !haveDragon {
		switch e.Clan {
		case 8:
			d.newbiePutItem(w, s, e, world.Item{Index: itemDragonRed, Effects: [3]world.Effect{noTradeEffect}})
			carryDirty = true
		case 7:
			d.newbiePutItem(w, s, e, world.Item{Index: itemDragonBlue, Effects: [3]world.Effect{noTradeEffect}})
			carryDirty = true
		}
	}
	if cargoDirty {
		w.SaveCargoThen(s, func(*world.World, *world.Session) {})
	}
	if carryDirty {
		w.SaveCharacterAsync(s)
	}
}
