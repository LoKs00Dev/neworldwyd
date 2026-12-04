package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func countItem(e *world.Entity, idx int16) int {
	n := 0
	for _, it := range e.Equip {
		if it.Index == idx {
			n++
		}
	}
	for _, it := range e.Carry {
		if it.Index == idx {
			n++
		}
	}
	return n
}

func TestClearCrown(t *testing.T) {
	d, w, _ := startCityTax(t)
	runInLoop(t, w, func() {
		s, e := w.SessionByName("Hero")
		e.Guild, e.GuildLevel, e.Clan = 7, guildLeaderLevel, 7
		e.Carry[0] = world.Item{Index: itemDragonRed} // other kingdom's dragon
		d.guildZones[guildNoatum].ChargeGuild = 7
		d.clearCrown(w, s, e)
		if countItem(e, itemCrown) != 1 || countItem(e, itemDragonBlue) != 1 || countItem(e, itemDragonRed) != 0 {
			t.Fatalf("owner leader: crown %d blue %d red %d", countItem(e, itemCrown), countItem(e, itemDragonBlue), countItem(e, itemDragonRed))
		}
		d.clearCrown(w, s, e) // idempotent: nothing duplicated
		if countItem(e, itemCrown) != 1 || countItem(e, itemDragonBlue) != 1 {
			t.Fatal("second pass duplicated the items")
		}
		e.GuildLevel = 0 // ex-leader after /handover
		d.clearCrown(w, s, e)
		if countItem(e, itemCrown)+countItem(e, itemDragonBlue)+countItem(e, itemDragonRed) != 0 {
			t.Fatal("ex-leader kept crown items")
		}
	})
}
