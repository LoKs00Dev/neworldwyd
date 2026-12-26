package handler

import (
	"context"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// setGuildFame changes a guild's fame and stores it, so it survives a restart
// (the legacy sends _MSG_GuildInfo to the DBSrv).
func (d *Dispatcher) setGuildFame(w *world.World, guildID uint16, fame int32) {
	if guildID == 0 {
		return
	}
	w.SetGuildFame(guildID, fame)
	d.persistGuildFame(w, guildID)
}

// resetGuildFameWeekly zeroes every guild's fame when Sunday starts
// (DBSrv/Server.cpp:2061-2083). As there, a server that is down at midnight
// skips that week.
func (d *Dispatcher) resetGuildFameWeekly(w *world.World) {
	last, now := d.fameCheck, d.now()
	d.fameCheck = now
	if last.IsZero() || now.Weekday() != time.Sunday || last.Weekday() == time.Sunday {
		return
	}
	for _, id := range w.GuildIDs() {
		if gi, _ := w.GuildInfo(id); gi.Fame != 0 {
			d.setGuildFame(w, id, 0)
		}
	}
}

// persistGuildFame keeps one save in flight per guild: concurrent saves could
// land out of order and leave an older score stored.
// shortcut: a failed save waits for the next fame change, and one in flight at
// shutdown can be lost; add it to the shutdown drain if that ever happens.
func (d *Dispatcher) persistGuildFame(w *world.World, guildID uint16) {
	if d.fameSaving[guildID] {
		return
	}
	d.fameSaving[guildID] = true
	info, _ := w.GuildInfo(guildID)
	p := w.Persistence()
	w.GoDetached(func() func(*world.World) {
		err := p.SaveGuildFame(context.Background(), guildID, info.Fame)
		return func(w *world.World) {
			delete(d.fameSaving, guildID)
			if err != nil {
				d.log.Warn("persist guild fame failed", "guild", guildID, "fame", info.Fame, "err", err)
				return
			}
			if now, _ := w.GuildInfo(guildID); now.Fame != info.Fame {
				d.persistGuildFame(w, guildID)
			}
		}
	})
}
