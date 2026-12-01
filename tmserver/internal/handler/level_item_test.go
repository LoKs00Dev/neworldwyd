package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/level"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestDoItemLevel levels a character from 28 to 29 (display 30) and checks the
// LevelItem.txt reward lands in the cargo per the file's build columns.
func TestDoItemLevel(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(481))
	c := enterWorld(t, addr)
	defer c.Close()

	d.levelItems = buildLevelItems([]content.LevelItem{
		{Level: 29, Class: 0, Type: 1, Index: 1147},   // TK STR
		{Level: 29, Class: 0, Type: 2, Index: 1148},   // TK INT
		{Level: 29, Class: 4, Type: 0, Index: 1606},   // every class, any build
		{Level: 149, Class: 0, Type: -1, Index: 2368}, // every class and build
	})
	tests := []struct {
		name        string
		class       uint8
		classMaster uint8
		str, intel  int16
		level       int32
		fullCargo   bool
		want        int16
	}{
		{name: "TK STR gets STR set", class: 0, classMaster: classMasterMortal, str: 50, intel: 5, level: 28, want: 1147},
		{name: "TK INT gets INT set", class: 0, classMaster: classMasterMortal, str: 5, intel: 50, level: 28, want: 1148},
		{name: "FM falls back to class-wide row", class: 1, classMaster: classMasterMortal, str: 5, intel: 50, level: 28, want: 1606},
		{name: "global row for any class", class: 2, classMaster: classMasterMortal, str: 50, level: 148, want: 2368},
		{name: "arch gets nothing", class: 0, classMaster: classMasterArch, str: 50, level: 28},
		{name: "no row at this level", class: 0, classMaster: classMasterMortal, str: 50, level: 29},
		{name: "full cargo gets nothing", class: 0, classMaster: classMasterMortal, str: 50, level: 28, fullCargo: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				s, e := w.SessionByName("Hero")
				cargo := &world.CargoState{}
				if tt.fullCargo {
					for i := range cargo.Items {
						cargo.Items[i] = world.Item{Index: 1}
					}
				}
				w.SetCargo(s.AccountID, cargo)
				e.Class, e.ClassMaster = tt.class, tt.classMaster
				e.BaseStr, e.BaseInt, e.BaseDex, e.BaseCon = tt.str, tt.intel, 5, 5
				e.Level = tt.level
				e.Exp = level.NextLevelExpTier(tt.level, tt.classMaster)
				d.applyLevelUps(w, s, e)
				if tt.fullCargo {
					if cargo.Items[world.MaxCargo-3].Index != 1 {
						t.Error("full cargo changed")
					}
					return
				}
				if got := cargo.Items[0].Index; got != tt.want {
					t.Errorf("cargo[0] = %d, want %d", got, tt.want)
				}
			})
		})
	}
}

func TestLevelItemBuild(t *testing.T) {
	tests := []struct {
		s, i, x, c int16
		want       int
	}{
		{50, 5, 5, 5, 1}, {5, 50, 5, 5, 2}, {5, 5, 50, 5, 3}, {5, 5, 5, 50, 0}, {50, 50, 5, 5, 0},
	}
	for _, tt := range tests {
		e := &world.Entity{BaseStr: tt.s, BaseInt: tt.i, BaseDex: tt.x, BaseCon: tt.c}
		if got := levelItemBuild(e); got != tt.want {
			t.Errorf("build(%d,%d,%d,%d) = %d, want %d", tt.s, tt.i, tt.x, tt.c, got, tt.want)
		}
	}
}

// TestApplySpecialBonusCelestialCap: a level-0 Celestial may put more than one
// mastery point per tree (_MSG_ApplyBonus.cpp:97 adds 3*400 to the cap); a
// level-0 Mortal stays at 1.
func TestApplySpecialBonusCelestialCap(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(481))
	c := enterWorld(t, addr)
	defer c.Close()
	for _, tt := range []struct {
		cm   uint8
		want int16
	}{{classMasterMortal, 1}, {classMasterCelestial, 5}} {
		runInLoop(t, w, func() {
			s, e := w.SessionByName("Hero")
			e.ClassMaster, e.Level, e.SpecialBonus, e.BaseSpecial = tt.cm, 0, 855, [4]int16{}
			for range 5 {
				d.applySpecialBonus(w, s, e, 1)
			}
			if e.BaseSpecial[1] != tt.want {
				t.Errorf("cm %d: BaseSpecial[1] = %d, want %d", tt.cm, e.BaseSpecial[1], tt.want)
			}
		})
	}
}

// TestEquipBonusSetAndAcAdd2 covers BASE_GetMobAbility's full-set EF_AC x1.05
// (Basedef.cpp:2508) and the EF_ACADD -> EF_ACADD2 substitution (:1717).
func TestEquipBonusSetAndAcAdd2(t *testing.T) {
	d := New(Config{})
	d.itemUnique = map[int]int{1101: 3, 1102: 3, 1103: 3, 1104: 3, 1105: 3, 1106: 4}
	d.itemPos = map[int]int{}
	d.itemEffects = map[int][]content.BaseEffect{}
	for i := 1101; i <= 1106; i++ {
		d.itemEffects[i] = []content.BaseEffect{{Eff: efAc, Val: 20}}
	}
	e := &world.Entity{}
	for slot := 1; slot <= 5; slot++ {
		e.Equip[slot] = world.Item{Index: int16(1100 + slot)}
	}
	if got := d.equipBonus(e).ac; got != 100*105/100 {
		t.Errorf("full set ac = %d, want 105", got)
	}
	e.Equip[5] = world.Item{Index: 1106}
	if got := d.equipBonus(e).ac; got != 100 {
		t.Errorf("mixed set ac = %d, want 100", got)
	}
	// ACADD2 in stEffect[1] replaces the item's EF_ACADD; in slot 0 it is ignored.
	e.Equip[5] = world.Item{Index: 1105, Effects: [3]world.Effect{{Effect: efAcAdd, Value: 7}, {Effect: efACAdd2, Value: 9}}}
	if got := d.equipBonus(e).ac; got != 105+9 {
		t.Errorf("acadd2 ac = %d, want 114", got)
	}
	e.Equip[5] = world.Item{Index: 1105, Effects: [3]world.Effect{{Effect: efACAdd2, Value: 9}, {Effect: efAcAdd, Value: 7}}}
	if got := d.equipBonus(e).ac; got != 105+7 {
		t.Errorf("acadd2 in slot 0 ac = %d, want 112", got)
	}
}

func TestApplyPvPPercent(t *testing.T) {
	tests := []struct {
		atk, def int32
		dmg      int
		want     int
	}{
		{0, 0, 500, 500},
		{10, 0, 500, 550},
		{0, 20, 500, 400},
		{10, 20, 1000, 880},
		{0, 100, 50, 50}, // 50/100*100 = 0 removed: integer truncation keeps 50
		{0, 100, 500, 1},
	}
	for _, tt := range tests {
		got := applyPvPPercent(&world.Entity{PvPDamage: tt.atk}, &world.Entity{ReflectPvP: tt.def}, tt.dmg)
		if got != tt.want {
			t.Errorf("pvp(%d,%d,%d) = %d, want %d", tt.atk, tt.def, tt.dmg, got, tt.want)
		}
	}
}

// TestEquipForceReflect: CMob.cpp:813-860 gem/Grade extras and the BM reflect.
func TestEquipForceReflect(t *testing.T) {
	d := New(Config{})
	d.itemGrades = map[int]int{1500: 6, 1501: 8, 1502: 0}
	sanc := func(level, gem int) world.Effect {
		return world.Effect{Effect: efSanc, Value: uint8(230 + (level-10)*4 + gem)}
	}
	e := &world.Entity{Class: 2}
	e.Equip[6] = world.Item{Index: 1500, Effects: [3]world.Effect{sanc(12, 1)}} // grade 6, +12, gem 1: 80*3
	e.Equip[2] = world.Item{Index: 1501, Effects: [3]world.Effect{sanc(10, 3)}} // grade 8: 20 + 80*1
	e.Equip[3] = world.Item{Index: 1502, Effects: [3]world.Effect{sanc(15, 3)}} // gem 3 +15: 40*6
	force, reflect := d.equipForceReflect(e)
	if force != 240 || reflect != 20+80+240 {
		t.Errorf("force/reflect = %d/%d, want 240/340", force, reflect)
	}
	e.LearnedSkill, e.Special[3] = 1<<17, 59
	if _, r := d.equipForceReflect(e); r != 340+10 {
		t.Errorf("BM reflect = %d, want 350", r)
	}
}
