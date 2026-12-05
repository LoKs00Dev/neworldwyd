package handler

import (
	"encoding/binary"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
)

// A monster wearing Nyerdes spends one refine level per death and stands up at
// full HP with no reward; the death at +0 breaks the fairy, the next one counts.
func TestMobNyerdesRevives(t *testing.T) {
	d, w, killer := mobKilledWorld(t)
	tmpl := expMobTemplate(1, 1000, 0)
	const equip13 = 140 + 13*8 // STRUCT_MOB.Equip[13]
	binary.LittleEndian.PutUint16(tmpl[equip13:], uint16(item769))
	tmpl[equip13+2], tmpl[equip13+3] = efSanc, 1
	id := w.SpawnMob(tmpl, 6, 5)
	if id < 0 {
		t.Fatal("SpawnMob failed")
	}
	mob := w.Entity(id)

	for death, wantFairy := range []bool{true, false} {
		mob.HP = 0
		d.mobKilled(w, killer, mob)
		if w.Entity(id) != mob || mob.HP != mob.MaxHP {
			t.Fatalf("death %d: mob must revive at full HP, hp=%d", death, mob.HP)
		}
		fairy := mob.Equip[fairyEquipSlot]
		if got := !fairy.Empty(); got != wantFairy || refine.Level(fairy) != 0 {
			t.Fatalf("death %d: fairy = %+v", death, fairy)
		}
		if killer.Exp != 0 {
			t.Fatalf("death %d: revived mob paid exp %d", death, killer.Exp)
		}
	}
	mob.HP = 0
	d.mobKilled(w, killer, mob)
	if w.Entity(id) == mob || killer.Exp == 0 {
		t.Fatalf("third death must kill and reward, exp=%d", killer.Exp)
	}
}
