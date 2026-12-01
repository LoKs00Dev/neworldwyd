package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// A Sephira book announces the skill and plays SetAffect(conn, 44, 20, 20)
// (_MSG_UseItem.cpp:1852-1858).
func TestSephiraBookAnnouncesAndFlashes(t *testing.T) {
	f := newRefineFixture(t, alwaysRate(0), nil)
	f.d.spells = content.NewSkillData([]content.Spell{{Index: 44, AffectType: 12, AffectTime: 8}})
	f.e.Carry[0] = world.Item{Index: 4200}

	f.d.useSkillBook(f.w, f.s, f.e, 0, volSephiraLo)

	if !f.e.HasAffect(12) {
		t.Error("affect from skill 44 not applied")
	}
	if got := f.w.SentOfType(f.s, protocol.MsgMessagePanel); got != 1 {
		t.Errorf("panel messages = %d, want 1 (_SN_Learn_Sephera)", got)
	}
}

// A summoner whose party has no free slot is told so (Server.cpp:3049-3053).
func TestSummonPartyFullTellsTheCaster(t *testing.T) {
	f := newRefineFixture(t, alwaysRate(0), nil)
	f.d.summonMobs = [][]byte{make([]byte, 816)}
	leader := f.w.Entity(f.w.SpawnMobAt(world.MobSpawn{Template: make([]byte, 816), X: 5, Y: 5, GenIndex: -1}))
	for i := range leader.PartyList {
		leader.PartyList[i] = 1
	}
	f.e.Leader = leader.ID

	if f.d.generateSummon(f.w, f.s, f.e, 0, 1) {
		t.Fatal("summoned into a full party")
	}
	if got := f.w.SentOfType(f.s, protocol.MsgMessagePanel); got != 1 {
		t.Errorf("panel messages = %d, want 1 (_NN_Party_Full_Cant_Summon)", got)
	}
}
