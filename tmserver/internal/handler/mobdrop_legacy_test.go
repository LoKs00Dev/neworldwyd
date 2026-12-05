package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Common drops roll their stats like SetItemBonus(item, mob level, 0, DropBonus)
// (MobKilled.cpp:2867).
func TestMobKilledCommonDropRollsItemBonus(t *testing.T) {
	d, w, killer := mobKilledWorld(t)
	d.itemPos = map[int]int{777: 64} // a weapon, so the bonus roll applies
	killer.EquipDropBonus = 16
	mob := w.Entity(w.SpawnMob(expMobTemplate(100, 0, 0), 6, 5))
	mob.Carry = [world.MaxCarry]world.Item{}
	mob.Carry[11] = world.Item{Index: 777}

	random := *w.Rand()
	random.Intn(1) // slot 11 is guaranteed but still draws
	want := world.Item{Index: 777}
	refine.ItemBonus(&want, int(mob.Level), false, 16, d.bonusItem(777), random.Rand)

	d.mobKilled(w, killer, mob)

	if got := killer.Carry[0]; got != want {
		t.Fatalf("drop = %+v, want rolled %+v", got, want)
	}
}

// A drop from slots 8-10 jumps the loop to slot 12, so slots 8-11 yield exactly
// one item per kill (MobKilled.cpp:2893-2894, slot 11 being guaranteed).
func TestMobKilledOneDropFromCommonSlots(t *testing.T) {
	d, w, killer := mobKilledWorld(t)
	early := 0
	for i := 0; i < 60; i++ {
		mob := w.Entity(w.SpawnMob(expMobTemplate(1, 0, 0), 6, 5))
		mob.Carry = [world.MaxCarry]world.Item{}
		for slot := 8; slot <= 11; slot++ {
			mob.Carry[slot] = world.Item{Index: int16(1000 + slot)}
		}
		killer.Carry = [world.MaxCarry]world.Item{}

		d.mobKilled(w, killer, mob)

		got := 0
		for _, it := range killer.Carry {
			if !it.Empty() {
				got++
			}
		}
		if got != 1 {
			t.Fatalf("kill %d dropped %d items from slots 8-11, want 1: %+v", i, got, killer.Carry[:4])
		}
		if killer.Carry[0].Index != 1011 {
			early++
		}
	}
	if early == 0 {
		t.Fatal("slots 8-10 never dropped in 60 kills")
	}
}

// Coliseum wave drops go through SetItemBonus(item, 0, 0, 0), which fills the
// empty effects of items 419/420 with noise pairs (MobKilled.cpp:1821).
func TestColiseumDropRollsItemBonus(t *testing.T) {
	d, w, killer := mobKilledWorld(t)
	for range 400 {
		id := w.SpawnMobAt(world.MobSpawn{Template: expMobTemplate(1, 0, 0), X: 6, Y: 5, GenIndex: 0})
		d.mobKilled(w, killer, w.Entity(id))
		if it := killer.Carry[0]; !it.Empty() {
			for i, ef := range it.Effects {
				if ef.Effect == 0 {
					t.Fatalf("drop %d effect %d is empty: %+v", it.Index, i, it.Effects)
				}
			}
			return
		}
	}
	t.Fatal("no Coliseum drop in 400 kills")
}

// The web panel's event drop is rolled with the monster's level (MobKilled.cpp:2752).
func TestWorldEventDropRollsItemBonus(t *testing.T) {
	d, w, killer := mobKilledWorld(t)
	d.itemPos = map[int]int{777: 64}
	w.SetWorldEventConfig(world.EventConfig{
		Version: 1, Enabled: true, ItemIndex: 777, Rate: 1,
		StartIndex: 1, CurrentIndex: 1, EndIndex: 5,
	})

	d.mobKilled(w, killer, w.Entity(w.SpawnMob(expMobTemplate(100, 0, 0), 6, 5)))

	if it := killer.Carry[0]; it.Index != 777 || it.Effects[1].Effect == 0 || it.Effects[2].Effect == 0 {
		t.Fatalf("event drop = %+v, want item 777 with rolled effects", it)
	}
}

// Dropped dust carries random noise pairs; the legacy still stacks it by index
// alone and writes the amount in slot 0 (_MSG_TradingItem.cpp:249-275).
func TestNoisyDustDropsStack(t *testing.T) {
	noisy := func(v uint8) world.Item {
		return world.Item{Index: itemLacDust, Effects: [3]world.Effect{
			{Effect: 59, Value: v}, {Effect: 59, Value: v + 1}, {Effect: 59, Value: v + 2},
		}}
	}
	src, dst := noisy(10), noisy(90)

	if !tryMergeItemStacks(&src, &dst) {
		t.Fatal("noisy dust of the same kind did not stack")
	}
	if !src.Empty() || stackAmount(dst) != 2 {
		t.Fatalf("src = %+v dst = %+v, want one stack of 2", src, dst)
	}
}
