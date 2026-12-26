package world

import (
	"maps"
	"slices"
)

// GuildInfo is the minimal guild metadata not modeled on Entity itself: the
// name and fame score, keyed by guild id (issue #131). Loaded from the
// dbServer at boot; fame changes are stored by handler.setGuildFame.
type GuildInfo struct {
	Name    string
	Fame    int32
	Citizen uint8 // GuildInfo.Citizen: the channel (ServerIndex+1) members inherit
	// SubNames are the sub-guild names of ranks 6, 7 and 8 (/subcreate).
	SubNames [3]string
}

// SetGuildSubName sets the sub-guild name of rank level (6-8). Loop-only.
func (w *World) SetGuildSubName(id uint16, level uint8, name string) {
	if level < 6 || level > 8 {
		return
	}
	gi := w.guilds[id]
	gi.SubNames[level-6] = name
	w.guilds[id] = gi
}

// GuildInfo returns the registered name/fame for a guild id, or false if
// nothing has been registered for it yet. Loop-only.
func (w *World) GuildInfo(id uint16) (GuildInfo, bool) {
	gi, ok := w.guilds[id]
	return gi, ok
}

// GuildIDs lists the guilds with registered metadata. Loop-only.
func (w *World) GuildIDs() []uint16 {
	return slices.Collect(maps.Keys(w.guilds))
}

// SetGuildName sets (or creates) a guild's registered name. Loop-only.
func (w *World) SetGuildName(id uint16, name string) {
	gi := w.guilds[id]
	gi.Name = name
	w.guilds[id] = gi
}

// SetGuildFame sets (or creates) a guild's registered fame. Loop-only.
func (w *World) SetGuildFame(id uint16, fame int32) {
	gi := w.guilds[id]
	gi.Fame = fame
	w.guilds[id] = gi
}

// SetGuildCitizen sets (or creates) a guild's citizenship channel. Loop-only.
func (w *World) SetGuildCitizen(id uint16, citizen uint8) {
	gi := w.guilds[id]
	gi.Citizen = citizen
	w.guilds[id] = gi
}
