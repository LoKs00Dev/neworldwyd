package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestSpawnBuffs covers the durations of SetAffect and SetTick with time 30000
// and level 200 (Server.cpp:9209-9300).
func TestSpawnBuffs(t *testing.T) {
	got := SpawnBuffs(content.NewSkillData([]content.Spell{
		{Index: 37, TickType: 22, TickValue: 100, AffectTime: 150},
		{Index: 5, AffectType: 11, AffectValue: 7, AffectTime: 2, TickType: 1, TickValue: 3},
		{Index: 6},
	}))
	want := map[int][]world.Affect{
		37: {{Type: 22, Value: 100, Level: 200, Time: 45300}},
		5:  {{Type: 11, Value: 7, Level: 200, Time: 900}, {Type: 1, Value: 3, Level: 200, Time: 2}},
	}
	if len(got) != len(want) {
		t.Fatalf("buffs = %+v", got)
	}
	for skill, list := range want {
		if len(got[skill]) != len(list) {
			t.Fatalf("skill %d = %+v", skill, got[skill])
		}
		for i, a := range list {
			if got[skill][i] != a {
				t.Errorf("skill %d[%d] = %+v, want %+v", skill, i, got[skill][i], a)
			}
		}
	}
}
