package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestUseExtractionCrystal(t *testing.T) {
	const plain, arch, boot = 1050, 1051, 1052
	d, w, _, run := pvpKilledFixture(t, 2185, 2100)
	d.itemEffects = map[int][]content.BaseEffect{
		arch: {{Eff: efMobType, Val: 1}},
		boot: {{Eff: efDamage, Val: 30}},
	}
	plus11 := world.Effect{Effect: efSanc, Value: 234}
	crystal := func(index int16, level uint8, e1 world.Effect) world.Item {
		return world.Item{Index: index, Effects: [3]world.Effect{{Effect: efItemLevel, Value: level}, e1, {Effect: efAc, Value: 7}}}
	}
	ac := world.Effect{Effect: efAc, Value: 40}
	dmg := world.Effect{Effect: efDamage, Value: 20}
	gear := func(index int16, sanc world.Effect) world.Item {
		return world.Item{Index: index, Effects: [3]world.Effect{sanc}}
	}

	tests := []struct {
		name    string
		crystal world.Item
		slot    int
		target  world.Item
		ok      bool
		want1   world.Effect
	}{
		{"chest", crystal(3022, 0, ac), 2, gear(plain, plus11), true, ac},
		{"weapon", crystal(3026, 0, dmg), 6, gear(plain, plus11), true, dmg},
		{"below +11", crystal(3022, 0, ac), 2, gear(plain, world.Effect{Effect: efSanc, Value: 9}), false, world.Effect{}},
		{"item level mismatch", crystal(3022, 3, ac), 2, gear(plain, plus11), false, world.Effect{}},
		{"arch crystal on arch item", crystal(3023, 6, ac), 3, gear(arch, plus11), true, ac},
		{"arch crystal on common item", crystal(3023, 6, ac), 3, gear(plain, plus11), false, world.Effect{}},
		{"cythera helm", crystal(3021, 6, ac), 1, gear(3500, plus11), true, ac},
		{"cythera crystal on common helm", crystal(3021, 6, ac), 1, gear(plain, plus11), false, world.Effect{}},
		{"boot damage never wraps", crystal(3025, 0, dmg), 5, gear(boot, plus11), true, world.Effect{Effect: efDamage, Value: 0}},
		{"empty slot", crystal(3024, 0, ac), 4, world.Item{}, false, world.Effect{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			run(func(s, _ *world.Session, e, _ *world.Entity) {
				e.Carry[0], e.Equip[tc.slot] = tc.crystal, tc.target
				d.useExtractionCrystal(w, s, e, 0)
				if used := e.Carry[0].Empty(); used != tc.ok {
					t.Errorf("crystal consumed = %v, want %v", used, tc.ok)
				}
				got := e.Equip[tc.slot]
				if !tc.ok {
					if got != tc.target {
						t.Errorf("target changed on refusal: %+v", got)
					}
					return
				}
				if got.Effects[0] != tc.target.Effects[0] || got.Effects[1] != tc.want1 || got.Effects[2] != tc.crystal.Effects[2] {
					t.Errorf("effects = %+v", got.Effects)
				}
			})
		})
	}
}
