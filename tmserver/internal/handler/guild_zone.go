package handler

import "github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"

const (
	// guildZoneAttr is AttributeMap bit 0x20: the guild-only cells inside a city.
	guildZoneAttr = 0x20
	// guildZoneMaxLevel is MAX_LEVEL; higher stored levels (GM) pass.
	guildZoneMaxLevel = 399

	nnOnlyGuildZone = "Voc\xea n\xe3o pode entrar na zona de outra guilda." // _NN_Only_Guild_Members (47)
)

// guildZoneGuard ports the second attribute check of _MSG_Action
// (_MSG_Action.cpp:224-236): a move onto a 0x20 cell of a city whose owner is
// not the mover's guild is refused with a recall. An unowned city (guild 0) is
// open to the guildless only, as in the legacy. It reports whether it refused.
func (d *Dispatcher) guildZoneGuard(w *world.World, s *world.Session, e *world.Entity, x, y int16) bool {
	if d.attrs == nil || x < 0 || y < 0 || d.attrs.At(int(x)/4, int(y)/4)&guildZoneAttr == 0 {
		return false
	}
	zone := world.Village(x, y)
	if e.Level > guildZoneMaxLevel || zone < 0 || d.guildZones[zone].ChargeGuild == e.Guild {
		return false
	}
	d.sendClientMessage(w, s, nnOnlyGuildZone)
	d.recall(w, s, e)
	return true
}
