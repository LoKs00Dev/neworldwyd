package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Server maintenance commands of the legacy ProcessImple.

// SetGeneratorLoader installs the NPCGener.txt reader behind +reloadnpc. It runs
// off the loop and returns nil when the file cannot be read.
func (d *Dispatcher) SetGeneratorLoader(load func() []*world.Generator) { d.loadGenerators = load }

// gmReloadNPC is +reloadnpc (imple.cpp:842-846, ReadNPCGenerator).
func (d *Dispatcher) gmReloadNPC(w *world.World, s *world.Session) {
	load := d.loadGenerators
	if load == nil {
		d.sendClientMessage(w, s, "RELOADNPC unavailable")
		return
	}
	w.GoDetached(func() func(*world.World) {
		gens := load()
		return func(w *world.World) {
			if gens == nil {
				d.sendClientMessage(w, s, "RELOADNPC failed")
				return
			}
			w.ReloadGenerators(gens)
			d.sendClientMessage(w, s, "RELOADNPC")
		}
	})
}

// gmReloadGuild is +reloadguild (imple.cpp:847-851, ReadGuild) and
// +readguildname (imple.cpp:852-856): both live in the database here, so one
// reload brings names, zones and taxes.
func (d *Dispatcher) gmReloadGuild(w *world.World, s *world.Session, done string) {
	d.guildStateLoad = false
	d.ensureGuildStateLoaded(w)
	d.sendClientMessage(w, s, done)
}

// gmAttributeMap is +attmap (imple.cpp:1130-1136): the attribute of the GM's cell.
func (d *Dispatcher) gmAttributeMap(w *world.World, s *world.Session, e *world.Entity) {
	var attr byte
	if d.attrs != nil {
		attr = d.attrs.At(int(e.X)/4, int(e.Y)/4)
	}
	d.sendClientMessage(w, s, fmt.Sprintf("Atributo do mapa \xe9 %d", attr))
}

// gmRefreshView is +trn (imple.cpp:1180-1186): out and back, so the client
// redraws everything around.
func (d *Dispatcher) gmRefreshView(w *world.World, s *world.Session, e *world.Entity) {
	x, y := e.X, e.Y
	d.doTeleport(w, s, 4000, 4000)
	d.doTeleport(w, s, x, y)
}

// gmEventStatus is +event (imple.cpp:1587-1591).
func (d *Dispatcher) gmEventStatus(w *world.World, s *world.Session) {
	cfg := w.WorldEventConfig()
	d.sendClientMessage(w, s, fmt.Sprintf("item:%d index:%d-%d(%d) rate:1/%d [I:%t D:%t O:%t] %t",
		cfg.ItemIndex, cfg.StartIndex, cfg.EndIndex, cfg.CurrentIndex, cfg.Rate,
		cfg.Indexed, d.eventDelete, cfg.Enabled, d.expEvents.DoubleMode))
}
