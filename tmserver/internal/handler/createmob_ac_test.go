package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// GetCreateMob (GetFunc.cpp:1121-1127) replaces a monster's AC with a flag:
// 0 marks a summon, 1 anything else. Kefra's real AC of 0 made the client treat
// the boss as an ally and never swing.
func TestCreateMobAcFlag(t *testing.T) {
	d := New(Config{})
	for _, tc := range []struct {
		name     string
		clan     uint8
		ac, want int32
	}{
		{"boss without armour", 1, 0, 1},
		{"armoured monster", 1, 5000, 1},
		{"summon", summonClan, 300, 0},
	} {
		got := d.createMobFrom(&world.Entity{ID: world.MaxUser + 1, Clan: tc.clan, AC: tc.ac}, 0).Ac
		if got != tc.want {
			t.Errorf("%s: Ac = %d, want %d", tc.name, got, tc.want)
		}
	}
}
