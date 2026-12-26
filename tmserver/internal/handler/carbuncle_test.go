package handler

import (
	"path/filepath"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestCarbuncleWindAjudante covers the training-grounds Ajudante NPCs (MOB.Merchant
// 120 → CARBUNCLE_WIND, _MSG_Quest.cpp:2365): a Mortal/Arch below level 100 gets
// the four buffs (skills 41/43/44/45) for every SkillBar slot that is not 255;
// everyone else only hears _NN_Level_Limit2.
func TestCarbuncleWindAjudante(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	spells, err := content.LoadSkillData(filepath.Join("..", "..", "..", "Release", "Common", "SkillData.csv"))
	if err != nil {
		t.Fatal(err)
	}
	var npc int
	runInLoop(t, w, func() {
		d.spells = spells // the Kefra test server boots without SkillData
		npc = w.SpawnMob(npcTemplate(t, "Ajudante"), 6, 6)
		if npc < world.MaxUser {
			t.Fatal("spawn failed")
		}
	})
	tests := []struct {
		name      string
		class     uint8
		level     int32
		wantBuffs bool
	}{
		{name: "mortal level 1", class: classMasterMortal, level: 1, wantBuffs: true},
		{name: "arch level 99", class: classMasterArch, level: 99, wantBuffs: true},
		{name: "mortal level 100", class: classMasterMortal, level: 100},
		{name: "celestial", class: classMasterCelestial, level: 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				s, e := w.SessionByName("Hero")
				e.ClassMaster, e.Level = tt.class, tt.level
				e.Affect = [len(e.Affect)]world.Affect{}
				says := w.SentOfType(s, protocol.MsgMessageChat)

				d.quest(w, s, protocol.Header{}, protocol.EncodeStandardParm2(int32(npc), 0))

				for _, skill := range []int{41, 43, 44, 45} {
					sp, ok := d.spells.Get(skill)
					if !ok {
						t.Fatalf("skill %d missing from SkillData", skill)
					}
					if got := e.HasAffect(uint8(sp.AffectType)); got != tt.wantBuffs {
						t.Errorf("skill %d affect %d present = %v, want %v", skill, sp.AffectType, got, tt.wantBuffs)
					}
					for _, af := range e.Affect {
						if tt.wantBuffs && int(af.Type) == sp.AffectType && af.Time != 15 {
							t.Errorf("skill %d time = %d ticks, want 15 (120 s)", skill, af.Time)
						}
					}
				}
				if got := w.SentOfType(s, protocol.MsgMessageChat) - says; got < 1 {
					t.Errorf("NPC lines = %d, want at least 1", got)
				}
			})
		})
	}
}
