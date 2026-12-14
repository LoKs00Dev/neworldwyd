package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/level"
)

// TestMortalLevel35GetsPerdao: crossing stored level 34 (displayed 35) as a Mortal
// sets the Chaos Points to the Perdão maximum; other levels and tiers do not.
func TestMortalLevel35GetsPerdao(t *testing.T) {
	for _, c := range []struct {
		name   string
		from   int32
		to     int32
		master uint8
		want   uint8
	}{
		{"mortal crosses 35", 33, 34, classMasterMortal, pkPointMax},
		{"mortal jumps over 35", 30, 40, classMasterMortal, pkPointMax},
		{"mortal below 35 climbs the ramp", 20, 33, classMasterMortal, 147},
		{"mortal already past 35", 34, 40, classMasterMortal, 46},
		{"arch crossing 35 value", 33, 34, classMasterArch, 41},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, w, e := mobKilledWorld(t)
			e.ClassMaster = c.master
			e.Level = c.from
			e.PKPoint = 40
			e.Exp = level.NextLevelExp(c.to - 1)
			d.applyLevelUps(w, nil, e)
			if e.Level != c.to {
				t.Fatalf("level = %d, want %d", e.Level, c.to)
			}
			if e.PKPoint != c.want {
				t.Errorf("PKPoint = %d, want %d", e.PKPoint, c.want)
			}
		})
	}
}

// TestMortalPKPointRamp: one step per level, linear from 75 to 150 at stored level 34.
func TestMortalPKPointRamp(t *testing.T) {
	for lvl, want := range map[int32]uint8{0: 75, 1: 77, 17: 112, 33: 147, 34: 150, 99: 150} {
		if got := mortalPKPointTarget(lvl); got != want {
			t.Errorf("target(%d) = %d, want %d", lvl, got, want)
		}
	}
}
