package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestGuardaRealEvt1 ports GUARDA_REAL_EVT1 (_MSG_Quest.cpp:2664-2713, issue
// #323): one Bolsa da Sorte becomes a Baú de Runas of tier 1 or 3 (never 2).
func TestGuardaRealEvt1(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	var npc int
	runInLoop(t, w, func() {
		// Guarda_da_Sorte is the shipped Merchant 100 / EF_GRADE0 30 template
		// (NPCGener #6084, Armia 2098,2101).
		npc = w.SpawnMob(npcTemplate(t, "Guarda_da_Sorte"), 6, 6)
		if !isGuardaRealNPC(w.Entity(npc)) {
			t.Fatal("guarda real route failed")
		}
	})
	count := func(e *world.Entity, idx int16) int {
		n := 0
		for _, it := range e.Carry {
			if it.Index == idx {
				n++
			}
		}
		return n
	}
	t.Run("without the bag nothing changes", func(t *testing.T) {
		runInLoop(t, w, func() {
			s, e := w.SessionByName("Hero")
			e.Carry = [world.MaxCarry]world.Item{}
			d.quest(w, s, protocol.Header{}, protocol.EncodeStandardParm2(int32(npc), 0))
			if count(e, itemBauDeRunas) != 0 {
				t.Error("reward given without the Bolsa da Sorte")
			}
		})
	})
	t.Run("bags become tier 1 or 3 chests", func(t *testing.T) {
		runInLoop(t, w, func() {
			s, e := w.SessionByName("Hero")
			e.Carry = [world.MaxCarry]world.Item{}
			const bags = 20 // within the base carry limit
			for i := range bags {
				e.Carry[i] = world.Item{Index: itemBolsaDaSorte}
			}
			tiers := map[uint8]int{}
			for range bags {
				d.quest(w, s, protocol.Header{}, protocol.EncodeStandardParm2(int32(npc), 0))
			}
			if got := count(e, itemBolsaDaSorte); got != 0 {
				t.Fatalf("bags left = %d, want 0", got)
			}
			for _, it := range e.Carry {
				if it.Index == itemBauDeRunas {
					if it.Effects[0].Effect != guardaRealRuneEf {
						t.Fatalf("chest effect = %+v, want EF %d", it.Effects[0], guardaRealRuneEf)
					}
					tiers[it.Effects[0].Value]++
				}
			}
			if got := tiers[1] + tiers[3]; got != bags || tiers[2] != 0 {
				t.Errorf("tiers = %v, want %d chests of tier 1/3 only", tiers, bags)
			}
		})
	})
}
