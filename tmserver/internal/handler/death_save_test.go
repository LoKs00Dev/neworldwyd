package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// downedPlayer is a live-world player with 0 HP; deathSave needs its session.
func downedPlayer(f *refineFixture) *world.Entity {
	f.e.HP, f.e.MaxHP, f.e.MP, f.e.MaxMP = 0, 500, 0, 300
	f.e.BaseMaxHP, f.e.BaseMaxMP = 500, 300 // refreshEquip rederives the maxima
	return f.e
}

// Nyerdes in the fairy slot spends one refine level to keep its wearer alive and
// breaks when none is left (MobKilled.cpp:67-98).
func TestNyerdesSavesAndWears(t *testing.T) {
	f := newRefineFixture(t, alwaysRate(0), nil)
	e := downedPlayer(f)
	e.Equip[fairyEquipSlot] = refined(item769, 1)

	if !f.d.deathSave(f.w, f.s, e) {
		t.Fatal("Nyerdes did not save")
	}
	if e.HP != effectiveMaxHP(e) || e.HP <= 0 || f.s.ReqHp != e.HP {
		t.Errorf("HP = %d, ReqHp = %d, want full", e.HP, f.s.ReqHp)
	}
	if got := refine.Level(e.Equip[fairyEquipSlot]); got != 0 {
		t.Errorf("Nyerdes level = %d, want 0", got)
	}

	e.HP = 0
	if !f.d.deathSave(f.w, f.s, e) || !e.Equip[fairyEquipSlot].Empty() {
		t.Errorf("a +0 Nyerdes must save once more and break: %+v", e.Equip[fairyEquipSlot])
	}
	e.HP = 0
	if f.d.deathSave(f.w, f.s, e) {
		t.Error("saved with nothing to spend")
	}
}

// The Resurrection Scroll revives with full HP and MP, one unit per death
// (MobKilled.cpp:139-162).
func TestResurrectionScroll(t *testing.T) {
	f := newRefineFixture(t, alwaysRate(0), nil)
	e := downedPlayer(f)
	e.Carry[5] = world.Item{Index: itemResurrectScroll, Effects: [3]world.Effect{{Effect: efAmount, Value: 2}}}

	if !f.d.deathSave(f.w, f.s, e) {
		t.Fatal("the scroll did not save")
	}
	if e.HP != effectiveMaxHP(e) || e.MP != effectiveMaxMP(e) || e.HP <= 0 || e.MP <= 0 {
		t.Errorf("HP/MP = %d/%d, want full", e.HP, e.MP)
	}
	if e.Carry[5].Effects[0].Value != 1 {
		t.Errorf("scroll amount = %+v, want 1 left", e.Carry[5])
	}
}

// A saved victim skips the whole death: no EXP loss against a mob, no PvP
// penalties or kill credit against a player.
func TestDeathSaveSkipsPenalties(t *testing.T) {
	cases := map[string]func(d *Dispatcher, w *world.World, ks *world.Session, killer, victim *world.Entity){
		"mob hit": func(d *Dispatcher, w *world.World, _ *world.Session, killer, victim *world.Entity) {
			d.mobHitPlayerAfter(w, killer.ID, killer, victim)
		},
		"player hit": func(d *Dispatcher, w *world.World, ks *world.Session, killer, victim *world.Entity) {
			d.playerDowned(w, ks, killer, victim)
		},
	}
	for name, down := range cases {
		t.Run(name, func(t *testing.T) {
			d, w, _, run := pvpKilledFixture(t, 2185, 2100)
			var expLost int64
			var kills uint16
			var hp int32
			run(func(ks, _ *world.Session, killer, victim *world.Entity) {
				victim.HP, victim.Level, victim.Exp = 0, 100, 5_000_000
				victim.Carry[0] = world.Item{Index: itemResurrectScroll}
				before := killer.TotKill
				down(d, w, ks, killer, victim)
				expLost, kills, hp = 5_000_000-victim.Exp, uint16(killer.TotKill-before), victim.HP
			})
			if expLost != 0 || kills != 0 || hp <= 0 {
				t.Errorf("expLost = %d, kills = %d, HP = %d; want 0, 0, >0", expLost, kills, hp)
			}
		})
	}
}

// A Trovão / Aura Bestial tick that slays a player runs the PvP death flow.
func TestAuraKillRunsPvpDeath(t *testing.T) {
	ticks := map[string]func(d *Dispatcher, w *world.World, s *world.Session, e *world.Entity) bool{
		"thunder": func(d *Dispatcher, w *world.World, s *world.Session, e *world.Entity) bool {
			return d.applyThunderTick(w, s, e, 160)
		},
		"beast aura": func(d *Dispatcher, w *world.World, s *world.Session, e *world.Entity) bool {
			return d.applyBeastAuraTick(w, s, e, 160)
		},
	}
	for name, tick := range ticks {
		t.Run(name, func(t *testing.T) {
			d, w, _, run := pvpKilledFixture(t, 2185, 2100)
			var hp int32
			var kills int
			run(func(ks, _ *world.Session, killer, victim *world.Entity) {
				d.spells = content.NewSkillData([]content.Spell{
					{Index: 33, InstanceType: 4, InstanceValue: 220, MaxTarget: 5, Aggressive: 1},
					{Index: 52, InstanceType: 4, InstanceValue: 220, MaxTarget: 5, Aggressive: 1},
				})
				const dim = content.AttributeMapDim
				g := &content.Grid{Dim: dim, Data: make([]byte, dim*dim)}
				g.Data[int(killer.Y)/4*dim+int(killer.X)/4] = attrPvPArena
				d.attrs = g
				killer.PKMode, victim.PKMode = true, true
				before := killer.TotKill
				for range 50 { // a tick can be parried
					if victim.HP > 0 {
						victim.HP = 1
						tick(d, w, ks, killer)
					}
				}
				hp, kills = victim.HP, int(killer.TotKill-before)
			})
			if hp != 0 || kills != 1 {
				t.Errorf("victim HP = %d, kills = %d; want 0 and 1", hp, kills)
			}
		})
	}
}
