package world

import "testing"

// TestReloadGenerators: +reloadnpc swaps the recipes but keeps the live
// population, and DB-managed merchant slots keep their applied recipe.
func TestReloadGenerators(t *testing.T) {
	w := &World{}
	w.RegisterGenerators([]*Generator{
		{MinuteGenerate: 1, CurrentNumMob: 3},
		{DBManaged: true, MinuteGenerate: 7, CurrentNumMob: 1},
	})
	w.ReloadGenerators([]*Generator{{MinuteGenerate: 2}, {DBManaged: true}, {MinuteGenerate: 4}})

	if g := w.GeneratorAt(0); g.MinuteGenerate != 2 || g.CurrentNumMob != 3 {
		t.Errorf("slot 0 = %+v, want new recipe with 3 live", g)
	}
	if g := w.GeneratorAt(1); g.MinuteGenerate != 7 || g.CurrentNumMob != 1 {
		t.Errorf("slot 1 = %+v, want the DB-managed recipe kept", g)
	}
	if w.GeneratorCount() != 3 {
		t.Errorf("count = %d, want 3", w.GeneratorCount())
	}
}
