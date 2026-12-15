package handler

import (
	"fmt"
	"math"
	"strconv"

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
		d.eventPctBP = 0 // the 1/N rate takes over again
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

var eventZoneNames = [6]string{"servidor inteiro", "Armia", "Azran", "Erion", "Nippleheim", "Noatum"}

// gmEventScope is "+set evzone <0..5>" (0 = whole server, 1..5 = Armia, Azran,
// Erion, Nippleheim, Noatum; the mob must die inside the city rectangle) and
// "+set evpct <percent>" (0.01..100, replaces the 1/N rate). Not in the legacy.
func (d *Dispatcher) gmEventScope(w *world.World, s *world.Session, field string, f []string) {
	arg := ""
	if len(f) > 2 {
		arg = f[2]
	}
	switch field {
	case "evzone":
		n, err := strconv.Atoi(arg)
		if err != nil || n < 0 || n >= len(eventZoneNames) {
			d.sendClientMessage(w, s, "Uso: +set evzone <0=servidor 1=Armia 2=Azran 3=Erion 4=Nippleheim 5=Noatum>")
			return
		}
		d.eventZone = n
	case "evpct":
		p, err := strconv.ParseFloat(arg, 64)
		bp := int(math.Round(p * 100))
		if err != nil || bp < 1 || bp > 10000 {
			d.sendClientMessage(w, s, "Uso: +set evpct <0.01 a 100> (chance em % por morte)")
			return
		}
		d.eventPctBP = bp
		// The panel/legacy gate wants a non-zero 1/N rate; keep it as the nearest one.
		cfg := w.WorldEventConfig()
		cfg.Rate = int32(max(1, int(math.Round(10000/float64(bp)))))
		w.SetWorldEventConfig(cfg)
	}
	d.log.Info("gm event scope", "conn", s.Conn, "field", field, "arg", arg)
	pct := "1/rate"
	if d.eventPctBP > 0 {
		pct = fmt.Sprintf("%.2f%%", float64(d.eventPctBP)/100)
	}
	d.sendClientMessage(w, s, fmt.Sprintf("evento: local=%s chance=%s", eventZoneNames[d.eventZone], pct))
}
