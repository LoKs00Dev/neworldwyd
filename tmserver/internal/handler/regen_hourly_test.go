package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// RegenMob fires its hourly block every 450 calls x 8 s of a character's own
// alive time (Server.cpp:4870-4894): the egg cooldown drops by one per hour, not
// per second, and PKPoint recovers on the same counter.
func TestEggIncubationIsHourlyPerCharacter(t *testing.T) {
	const egg = 2304
	f := newRefineFixture(t, alwaysRate(0), nil)
	f.e.Equip[mountEquipSlot] = world.Item{Index: egg, Effects: [3]world.Effect{2: {Effect: efIncuDelay, Value: 3}}}
	f.e.PKPoint = 60
	delay := func() int { return itemInstanceAbility(f.e.Equip[mountEquipSlot], efIncuDelay) }

	for i := 1; i < hourlyRegenTicks; i++ {
		f.d.tickHourlyRegen(f.w, f.s, f.e)
	}
	if delay() != 3 || f.e.PKPoint != 60 {
		t.Fatalf("before the hour: delay = %d, PK = %d, want 3 and 60", delay(), f.e.PKPoint)
	}
	f.d.tickHourlyRegen(f.w, f.s, f.e)
	if delay() != 2 || f.e.PKPoint != 61 {
		t.Fatalf("at the hour: delay = %d, PK = %d, want 2 and 61", delay(), f.e.PKPoint)
	}
}
