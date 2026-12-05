package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// gmSetEvent is the +set ev* family driving the global event drop
// (imple.cpp:940-1020).
// shortcut: lives until restart or the next panel config change; the web panel
// is the persistent configuration.
func (d *Dispatcher) gmSetEvent(w *world.World, s *world.Session, field string, v int) {
	cfg := w.WorldEventConfig()
	switch field {
	case "evstart":
		cfg.StartIndex, cfg.CurrentIndex = int32(v), int32(v)
		cfg.LocalSerial = true
	case "evend":
		cfg.EndIndex = int32(v)
	case "evitem":
		cfg.ItemIndex = int32(v)
	case "evrate":
		cfg.Rate = int32(v)
	case "evindex":
		cfg.Indexed = v != 0
	case "evnotice":
		cfg.NoticeEnabled = v != 0
	case "evon":
		if v == 0 || cfg.StartIndex != 0 && cfg.EndIndex != 0 && cfg.Rate != 0 && cfg.ItemIndex != 0 {
			cfg.Enabled = v != 0
		}
	case "evdelete":
		d.eventDelete = v != 0
	}
	w.SetWorldEventConfig(cfg)
	d.log.Info("gm event setting", "conn", s.Conn, "field", field, "value", v)
	d.sendClientMessage(w, s, fmt.Sprintf("item:%d index:%d-%d(%d) rate:1/%d [I:%t D:%t O:%t N:%t]",
		cfg.ItemIndex, cfg.StartIndex, cfg.EndIndex, cfg.CurrentIndex, cfg.Rate,
		cfg.Indexed, d.eventDelete, cfg.Enabled, cfg.NoticeEnabled))
}
