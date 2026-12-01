package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// A city tax collector (MOB.Merchant 6) wears the guild that owns the zone its
// level names (Server.cpp:3640-3647).
func TestCreateMobTaxCollectorWearsOwnerGuild(t *testing.T) {
	d := New(Config{})
	d.guildZones[2].ChargeGuild = 77
	for _, tt := range []struct {
		name     string
		merchant uint8
		id       int
		level    int32
		want     uint16
	}{
		{name: "collector of an owned zone", merchant: 6, id: world.MaxUser, level: 2, want: 77},
		{name: "collector of a free zone", merchant: 6, id: world.MaxUser, level: 1, want: 0},
		{name: "level outside the zones", merchant: 6, id: world.MaxUser, level: 9, want: 5},
		{name: "ordinary merchant", merchant: 1, id: world.MaxUser, level: 2, want: 5},
		{name: "player slot", merchant: 6, id: 1, level: 2, want: 5},
	} {
		tmpl := make([]byte, 816)
		tmpl[17] = tt.merchant // MOB.Merchant
		e := &world.Entity{ID: tt.id, Template: tmpl, Level: tt.level, Guild: 5}
		if got := d.createMobFrom(e, 0).Guild; got != tt.want {
			t.Errorf("%s: guild = %d, want %d", tt.name, got, tt.want)
		}
	}
}
