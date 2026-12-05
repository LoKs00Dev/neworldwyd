package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// A pet's hit on a monster pays its nearby owner a share of the monster's EXP,
// proportional to the damage and capped at 12000 (Server.cpp:9985-10029).
func TestSummonHitExp(t *testing.T) {
	owner := &world.Entity{ID: 1, Level: 10, X: 10, Y: 10}
	pet := &world.Entity{ID: world.MaxUser, Summoner: 1, Clan: summonClan, Level: 10, X: 12, Y: 10}
	mob := &world.Entity{ID: world.MaxUser + 1, Level: 10, Exp: 1000, HP: 500, MaxHP: 1000}

	for _, tc := range []struct {
		name string
		edit func(o, p, m *world.Entity)
		dmg  int
		want int64
	}{
		{"share of damage", nil, 100, 100},
		{"overkill counts only the HP left", nil, 9000, 500},
		{"cap", func(_, _, m *world.Entity) { m.Exp = 1_000_000 }, 500, 12000},
		{"owner level differs", func(o, _, _ *world.Entity) { o.Level = 11 }, 100, 0},
		{"pet 46 cells away", func(_, p, _ *world.Entity) { p.X = 56 }, 100, 0},
		{"summon target", func(_, _, m *world.Entity) { m.Clan = summonClan }, 100, 0},
		{"not a pet", func(_, p, _ *world.Entity) { p.Summoner = 0 }, 100, 0},
	} {
		o, p, m := *owner, *pet, *mob
		if tc.edit != nil {
			tc.edit(&o, &p, &m)
		}
		if got := summonHitExp(&o, &p, &m, tc.dmg); got != tc.want {
			t.Errorf("%s: exp = %d, want %d", tc.name, got, tc.want)
		}
	}
}
