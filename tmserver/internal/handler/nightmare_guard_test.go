package handler

import (
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// The NPCs to protect (NPCGener blocks 270-274 / 285-291 / 302-309) used to be
// wiped by the boot-time map clear and never came back. They now exist for the
// length of each admitted cycle, in their own nightmare map.
func TestNightmareGuardsLiveForTheCycle(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	runInLoop(t, w, func() {
		installNightmareGenerators(w)
		gens := make([]*world.Generator, 2395)
		for kind, span := range nightmareGuards {
			for idx := span[0]; idx <= span[1]; idx++ {
				gens[idx] = &world.Generator{LeaderTmpl: kefraBossMob(0), MaxNumMob: 1, MinuteGenerate: -1,
					SegX: [5]int16{nightmareDestinations[kind][0] + int16(idx-span[0])}, SegY: [5]int16{nightmareDestinations[kind][1]}}
			}
		}
		w.RegisterGenerators(gens)
		now := nightmareTestTime(2, 0)
		d.now = func() time.Time { return now }
		d.tickNightmare(w) // boot: nothing is admitted yet
		if kefraEntity(w, 302) != nil {
			t.Error("guards present before any cycle opened")
		}
		now = nightmareTestTime(10, 0) // Arcane (5) and Mystic opened; Normal opened at :00, before the boot tick
		d.tickNightmare(w)
		for kind, span := range nightmareGuards {
			for idx := span[0]; idx <= span[1]; idx++ {
				want := kind != 0
				if got := kefraEntity(w, idx) != nil; got != want {
					t.Errorf("generator %d (kind %d) spawned = %v, want %v", idx, kind, got, want)
				}
			}
		}
		now = nightmareTestTime(29, 30) // past the 19-minute end
		d.tickNightmare(w)
		if kefraEntity(w, 302) != nil {
			t.Error("guards survived the end of the cycle")
		}
		now = nightmareTestTime(30, 0) // next Arcane opening
		d.tickNightmare(w)
		if kefraEntity(w, 302) == nil {
			t.Error("guards missing in the next cycle")
		}
	})
}
