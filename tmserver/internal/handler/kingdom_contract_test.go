package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestUseKingdomContract(t *testing.T) {
	d, w, s, e := startOnePlayer(t)
	for _, tc := range []struct {
		name  string
		clan  uint8
		vol   int
		state uint8
		spent bool
	}{
		{"no kingdom", 0, 41, 2, false},
		{"Akelonia on Hekalotia contract", clanAkelonia, 41, 2, false},
		{"Hekalotia on Akelonia contract", clanHekalotia, 46, 2, false},
		{"outside the war", clanHekalotia, 41, 0, false},
		{"Hekalotia in war", clanHekalotia, 41, 2, true},
		{"Akelonia in war", clanAkelonia, 46, 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				d.summonMobs = make([][]byte, 40)
				for i := range d.summonMobs {
					d.summonMobs[i] = make([]byte, 816)
				}
				d.despawnSummonsOf(w, s.Conn, s.Conn)
				e.Clan = tc.clan
				d.castleWar.state = tc.state
				e.Carry[0] = world.Item{Index: 436}
				d.useKingdomContract(w, s, e, 0, tc.vol)
				if spent := e.Carry[0].Empty(); spent != tc.spent {
					t.Fatalf("spent = %v, want %v", spent, tc.spent)
				}
				pets := 0
				for _, id := range e.PartyList {
					if pet := w.Entity(id); id >= world.MaxUser && pet != nil {
						pets++
						if pet.Affect[0].Time != summonPermanentTicks {
							t.Errorf("lifespan = %d, want permanent", pet.Affect[0].Time)
						}
					}
				}
				if want := map[bool]int{true: 1}[tc.spent]; pets != want {
					t.Errorf("pets = %d, want %d", pets, want)
				}
			})
		})
	}
}
