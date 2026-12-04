package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// kingdomCape is the mantle a fixture must wear to belong to clan 7 or 8.
func kingdomCape(clan uint8) world.Item {
	switch clan {
	case clanHekalotia:
		return world.Item{Index: 3197}
	case clanAkelonia:
		return world.Item{Index: 3198}
	}
	return world.Item{}
}

// BASE_GetCurrentScore derives a player's kingdom from the mantle (Basedef.cpp:3213-3247).
func TestRefreshScoreClanFromCape(t *testing.T) {
	d := New(Config{})
	for _, tc := range []struct {
		name       string
		clan, want uint8
		cape       int16
	}{
		{"blue cape", 0, clanAkelonia, 3198},
		{"red cape", 0, clanHekalotia, 3197},
		{"swapped cape", clanHekalotia, clanAkelonia, 544},
		{"no cape leaves kingdom", clanAkelonia, 0, 0},
		{"no cape leaves clan 9", 9, 0, 0},
		{"other clan kept", 3, 3, 0},
		{"summon clan wins", summonClan, summonClan, 3198},
	} {
		e := testPlayerEntity()
		e.Clan = tc.clan
		e.Equip[capeEquipSlot] = world.Item{Index: tc.cape}
		d.refreshScore(e)
		if e.Clan != tc.want {
			t.Errorf("%s: clan = %d, want %d", tc.name, e.Clan, tc.want)
		}
	}
}
