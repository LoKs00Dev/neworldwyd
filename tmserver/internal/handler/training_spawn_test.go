package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestFreshCharacterSpawnsOnTrainingField: a brand-new Mortal (no gear, level 0,
// no saved position) logs in by the Chefe_de_Treino; anyone else keeps the city.
func TestFreshCharacterSpawnsOnTrainingField(t *testing.T) {
	db := newDB()
	db.loads = map[int64]world.CharacterState{
		7:  {Slot: 0, Name: "Novo", HP: 100, MaxHP: 100, ClassMaster: classMasterMortal},
		11: {Slot: 0, Name: "Velho", Level: 5, HP: 100, MaxHP: 100, ClassMaster: classMasterMortal},
	}
	addr, _, w, _ := startKefraServer(t, db)
	a := enterWorldAs(t, addr, "tester")
	defer a.Close()
	b := enterWorldAs(t, addr, "tradeb")
	defer b.Close()
	near := func(e *world.Entity) bool {
		return abs16(e.X-trainingFieldSpawnX) <= 6 && abs16(e.Y-trainingFieldSpawnY) <= 6
	}
	runInLoop(t, w, func() {
		_, n := w.SessionByName("Novo")
		_, v := w.SessionByName("Velho")
		if !near(n) {
			t.Errorf("new character at %d,%d, want near the training field", n.X, n.Y)
		}
		if near(v) {
			t.Errorf("existing character moved to the training field")
		}
	})
}
