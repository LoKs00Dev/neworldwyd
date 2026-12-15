package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestEventDropZoneAndPercent: +set evzone limits the event drop to mobs dying
// inside one city rectangle, and +set evpct replaces the 1/N roll.
func TestEventDropZoneAndPercent(t *testing.T) {
	d, w, s, _ := startOnePlayer(t)
	runInLoop(t, w, func() {
		e := w.Entity(s.Conn)
		for _, cmd := range []string{"set evstart 1", "set evend 1000", "set evitem 413", "set evrate 1", "set evon 1", "set evzone 1", "set evpct 100"} {
			d.runLegacyGM(w, s, cmd)
		}
		if d.eventZone != 1 || d.eventPctBP != 10000 {
			t.Fatalf("zone=%d pct=%d", d.eventZone, d.eventPctBP)
		}
		count := func() (n int) {
			for _, it := range e.Carry {
				if it.Index == 413 {
					n++
				}
			}
			return
		}
		field := &world.Entity{X: 100, Y: 100}   // outside every city
		armia := &world.Entity{X: 2100, Y: 2100} // inside Armia (2052-2171, 2052-2163)
		d.tryWorldEventDrop(w, e, field)
		if count() != 0 {
			t.Fatal("dropped outside the chosen city")
		}
		d.tryWorldEventDrop(w, e, armia)
		if count() != 1 {
			t.Fatalf("no drop inside Armia at 100%%: %d", count())
		}
		d.runLegacyGM(w, s, "set evzone 0")
		d.tryWorldEventDrop(w, e, field)
		if count() != 2 {
			t.Fatal("zone 0 must cover the whole server")
		}
		d.runLegacyGM(w, s, "set evpct 0.0")
		if d.eventPctBP != 10000 {
			t.Fatal("bad percent changed the setting")
		}
	})
}
