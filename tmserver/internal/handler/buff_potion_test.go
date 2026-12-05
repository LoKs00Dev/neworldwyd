package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Divine and Vigor are separate affect branches and both apply, in slot order;
// Divine also raises Magic by 20% (Basedef.cpp:4551-4597).
func TestDivineAndVigorStack(t *testing.T) {
	e := &world.Entity{MaxHP: 1000, MaxMP: 2000, Magic: 300}
	e.Affect[0] = world.Affect{Type: world.AffectDivine}
	if hp, mp, mg := effectiveMaxHP(e), effectiveMaxMP(e), effectiveMagic(e); hp != 1200 || mp != 2400 || mg != 360 {
		t.Fatalf("divine: hp %d mp %d magic %d, want 1200 2400 360", hp, mp, mg)
	}
	e.Affect[1] = world.Affect{Type: world.AffectVigor}
	if hp, mp, mg := effectiveMaxHP(e), effectiveMaxMP(e), effectiveMagic(e); hp != 1320 || mp != 2640 || mg != 360 {
		t.Fatalf("divine+vigor: hp %d mp %d magic %d, want 1320 2640 360", hp, mp, mg)
	}
	e.Affect[0] = world.Affect{}
	if hp, mg := effectiveMaxHP(e), effectiveMagic(e); hp != 1100 || mg != 300 {
		t.Fatalf("vigor: hp %d magic %d, want 1100 300", hp, mg)
	}
}
