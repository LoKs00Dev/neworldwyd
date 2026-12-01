package handler

import (
	"encoding/binary"
	"log/slog"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Gear EF_REGENHP/EF_REGENMP sum into Entity.RegenHP/RegenMP, clamped 0..255
// (Basedef.cpp:4657-4671).
func TestGearRegenSumClamped(t *testing.T) {
	const helm, boots = 9001, 9002
	f := newRefineFixture(t, nil, map[int][]content.BaseEffect{
		helm:  {{Eff: efRegenHP, Val: 200}, {Eff: efRegenMP, Val: 20}},
		boots: {{Eff: efRegenHP, Val: 100}},
	})
	f.e.Equip[1] = world.Item{Index: helm}
	f.e.Equip[5] = world.Item{Index: boots}
	f.d.refreshScore(f.e)
	if f.e.RegenHP != 255 || f.e.RegenMP != 20 {
		t.Fatalf("regen = %d/%d, want 255/20", f.e.RegenHP, f.e.RegenMP)
	}
}

// Mob melee: fairy 786 sanc 3 removes dmg/(3*2); 1937 removes dmg/2000.
func TestMobHitHpLossFairy(t *testing.T) {
	e := &world.Entity{}
	if got := mobHitHpLoss(e, 600); got != 600 {
		t.Fatalf("no fairy: %d", got)
	}
	e.Equip[fairyEquipSlot] = world.Item{Index: 786, Effects: [3]world.Effect{{Effect: efSanc, Value: 3}}}
	if got := mobHitHpLoss(e, 600); got != 100 {
		t.Fatalf("786 sanc3: %d, want 100", got)
	}
	e.Equip[fairyEquipSlot] = world.Item{Index: 1937}
	if got := mobHitHpLoss(e, 4000); got != 2 {
		t.Fatalf("1937: %d, want 2", got)
	}
}

// A mob whose SkillBar[0..2] all hold one fire skill (InstanceType 3) always
// picks it and scales by Resist[1]; an empty bar is a plain hit (resist -1).
func TestMobAttackSkillPick(t *testing.T) {
	const fire = 40
	d := New(Config{Log: slog.New(slog.DiscardHandler), Spells: content.NewSkillData([]content.Spell{{Index: fire, InstanceType: 3}})})
	w := world.New(world.Config{GridDim: 16}, slog.New(slog.DiscardHandler), nil, nil)
	tpl := make([]byte, 816)
	copy(tpl[mobSkillBarOffset:], []byte{fire, fire, fire, skillBarEmpty})
	mob := &world.Entity{Template: tpl}
	for range 50 {
		_, skill, resist := d.mobAttackSkill(w, mob, &world.Entity{})
		if skill != fire || resist != 1 {
			t.Fatalf("skill %d resist %d, want %d/1", skill, resist, fire)
		}
	}
	_, skill, resist := d.mobAttackSkill(w, &world.Entity{}, &world.Entity{})
	if skill != -1 || resist != -1 {
		t.Fatalf("empty bar: skill %d resist %d", skill, resist)
	}
	if got := mobSkillParry(100, 79); got != 30 {
		t.Fatalf("parry 79 = %d", got)
	}
}

// Mob affects expire on the 8s phase and poison drains 10*(100-LearnedSkill/1000).
func TestSweepMobAffects(t *testing.T) {
	d := New(Config{Log: slog.New(slog.DiscardHandler)})
	w := world.New(world.Config{GridDim: 16}, slog.New(slog.DiscardHandler), nil, nil)
	tpl := aggressiveMob()
	binary.LittleEndian.PutUint32(tpl[mobLearnedSkillOffset:], 50000) // poison loss 500
	id := w.SpawnMob(tpl, 5, 5)
	mob := w.Entity(id)
	mob.Affect[0] = world.Affect{Type: 20, Time: 2}
	mob.Affect[1] = world.Affect{Type: 11, Time: 1}
	d.tickCount = id % affectTickPeriod
	d.sweepMobAffects(w)
	if mob.HP != 300 || mob.Affect[1].Type != 0 || mob.Affect[0].Time != 1 {
		t.Fatalf("hp %d aff0 %+v aff1 %+v", mob.HP, mob.Affect[0], mob.Affect[1])
	}
	d.sweepMobAffects(w)
	if mob.HP != 1 || mob.Affect[0].Type != 0 {
		t.Fatalf("second tick: hp %d aff0 %+v", mob.HP, mob.Affect[0])
	}
}

// The fairy drops a dead or out-of-range target and ignores a plain fairy.
func TestFairyAttackTargetGate(t *testing.T) {
	d := New(Config{Log: slog.New(slog.DiscardHandler)})
	w := world.New(world.Config{GridDim: 64}, slog.New(slog.DiscardHandler), nil, nil)
	id := w.SpawnMob(aggressiveMob(), 50, 50)
	s := &world.Session{Conn: 1, Mode: world.UserPlay, CurrentTarget: id}
	e := &world.Entity{ID: 1, HP: 100, X: 5, Y: 5}
	d.fairyAttack(w, s, e) // no attack fairy: target kept
	if s.CurrentTarget != id {
		t.Fatal("plain Equip[13] cleared the target")
	}
	e.Equip[fairyEquipSlot] = world.Item{Index: 753}
	d.fairyAttack(w, s, e) // mob 45 cells away: out of view
	if s.CurrentTarget != 0 {
		t.Fatal("out-of-range target kept")
	}
}

// PvP fairy: a player target needs the owner in PK mode; a guildmate never.
func TestFairyCanTargetPlayer(t *testing.T) {
	d := New(Config{Log: slog.New(slog.DiscardHandler)})
	w := world.New(world.Config{GridDim: 64}, slog.New(slog.DiscardHandler), nil, nil)
	owner := &world.Entity{ID: 1, HP: 100, X: 5, Y: 5}
	if d.fairyCanTarget(w, owner, 2) {
		t.Fatal("missing target accepted")
	}
	if d.fairyCanTarget(w, owner, owner.ID) {
		t.Fatal("self accepted")
	}
}

// Area hit: fairy 786 divides by the bare sanc; an empty EnemyList sends nothing.
func TestMobAreaAttackBasics(t *testing.T) {
	e := &world.Entity{}
	e.Equip[fairyEquipSlot] = world.Item{Index: 786, Effects: [3]world.Effect{{Effect: efSanc, Value: 3}}}
	if got := mobAreaHpLoss(e, 600); got != 200 {
		t.Fatalf("area 786 sanc3 = %d, want 200", got)
	}
	d := New(Config{Log: slog.New(slog.DiscardHandler)})
	w := world.New(world.Config{GridDim: 16}, slog.New(slog.DiscardHandler), nil, nil)
	d.mobAreaAttack(w, world.MaxUser, &world.Entity{ID: world.MaxUser}) // must not panic
}

// Guild members inherit the guild's channel; the leader's CreateMob carries 0x80.
func TestGuildCitizenAndMedal(t *testing.T) {
	d := New(Config{Log: slog.New(slog.DiscardHandler)})
	w := world.New(world.Config{GridDim: 16}, slog.New(slog.DiscardHandler), nil, nil)
	w.SetGuildCitizen(7, 2)
	m := &world.Entity{ID: 2, Guild: 7, Citizen: 0}
	inheritGuildCitizen(w, m)
	if m.Citizen != 2 {
		t.Fatalf("citizen = %d, want 2", m.Citizen)
	}
	solo := &world.Entity{ID: 3, Guild: 8, Citizen: 1} // guild with no channel: keep own
	inheritGuildCitizen(w, solo)
	if solo.Citizen != 1 {
		t.Fatalf("citizen = %d, want 1", solo.Citizen)
	}
	lead := &world.Entity{ID: 4, Guild: 7, GuildLevel: guildLeaderLevel}
	if ct := d.createMobFrom(lead, 0).CreateType; ct&0x80 == 0 {
		t.Fatalf("leader CreateType = %#x, want 0x80 bit", ct)
	}
	sub := &world.Entity{ID: 5, Guild: 7, GuildLevel: 6}
	if ct := d.createMobFrom(sub, 2).CreateType; ct != 0x42 {
		t.Fatalf("sub CreateType = %#x, want 0x42", ct)
	}
}

// Trovão/Aura Bestial reach a player only with the caster in PK mode on a 0x40
// tile and a victim who has K on.
func TestThunderTargetPlayerGates(t *testing.T) {
	d := New(Config{Log: slog.New(slog.DiscardHandler)})
	w := world.New(world.Config{GridDim: 16}, slog.New(slog.DiscardHandler), nil, nil)
	caster := &world.Entity{ID: 1, X: 5, Y: 5, PKMode: true}
	victim := &world.Entity{ID: 2, Mode: world.MobUser, HP: 100, PKMode: true}
	if d.validThunderTarget(w, caster, victim) {
		t.Fatal("player hit outside a PvP tile")
	}
	const dim = content.AttributeMapDim
	g := &content.Grid{Dim: dim, Data: make([]byte, dim*dim)}
	g.Data[int(caster.Y)/4*dim+int(caster.X)/4] = attrPvPArena
	d.attrs = g
	if !d.validThunderTarget(w, caster, victim) {
		t.Fatal("PK caster on arena tile did not target a K-on player")
	}
	caster.PKMode = false
	if d.validThunderTarget(w, caster, victim) {
		t.Fatal("caster without PK mode targeted a player")
	}
	caster.PKMode, victim.PKMode = true, false
	victim.PKPoint = pkPointNeutral
	if d.validThunderTarget(w, caster, victim) {
		t.Fatal("clean K-off victim targeted")
	}
}
