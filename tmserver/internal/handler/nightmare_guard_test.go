package handler

import (
	"encoding/binary"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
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

// The client hides the NPC counter 6 s after the last MsgMobLeft, so each send is
// MsgMobLeft (clock refresh) then MsgRemainPair ("alive / total").
func TestNightmareGuardCounterWire(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	runInLoop(t, w, func() {
		installNightmareGenerators(w)
		gens := make([]*world.Generator, 2395)
		for idx := nightmareGuards[0][0]; idx <= nightmareGuards[0][1]; idx++ {
			gens[idx] = &world.Generator{LeaderTmpl: kefraBossMob(0), MaxNumMob: 1, MinuteGenerate: -1,
				SegX: [5]int16{nightmareDestinations[0][0] + int16(idx-nightmareGuards[0][0])}, SegY: [5]int16{nightmareDestinations[0][1]}}
		}
		for kind, span := range nightmareGenerators {
			for idx := span[0]; idx <= span[1]; idx++ {
				gens[idx] = w.GeneratorAt(idx)
				_ = kind
			}
		}
		w.RegisterGenerators(gens)
		now := nightmareTestTime(0, 0)
		d.now = func() time.Time { return now }
		d.tickNightmare(w)
		now = nightmareTestTime(3, 59)
		d.tickNightmare(w)
		s, _ := w.SessionByName("Hero")
		e := w.Entity(s.Conn)
		e.ClassMaster = 2
		e.Carry[0] = world.Item{Index: 3390}
		w.SetEntityPos(s.Conn, 2440, 1950)
		d.useNightmareScroll(w, s, e, 0, 0)
	})
	expect(t, c, protocol.MsgStartTime)
	if body := expect(t, c, protocol.MsgMobLeft); len(body) != 4 || binary.LittleEndian.Uint32(body) == 0 {
		t.Errorf("mob left=%v", body)
	}
	if body := expect(t, c, protocol.MsgRemainPair); len(body) != 8 || binary.LittleEndian.Uint32(body) != binary.LittleEndian.Uint32(body[4:]) {
		t.Errorf("pair=%v", body)
	}
}
