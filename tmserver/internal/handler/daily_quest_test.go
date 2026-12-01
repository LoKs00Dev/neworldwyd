package handler

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// testQuests defines quests 1..5, all alike: 2 of face 202, 1 of 203, 1 of 204.
func testQuests() map[int]content.DailyQuest {
	out := map[int]content.DailyQuest{}
	for i := 1; i <= 5; i++ {
		out[i] = content.DailyQuest{
			Index: int16(i), Mob: [3]int16{202, 203, 204}, Qty: [3]int16{2, 1, 1},
			Exp: 1000, Gold: 500, Item: 419, Effects: [3][2]uint8{{61, 5}},
		}
	}
	return out
}

func faceMob(face int) *world.Entity {
	tmpl := expMobTemplate(50, 0, 0)
	binary.LittleEndian.PutUint16(tmpl[mobFaceOffset:], uint16(face))
	return &world.Entity{ID: 2000, Template: tmpl}
}

// A quest is drawn on login once a day passed since the last draw
// (ProcessDBMessage.cpp:1103-1125), with fresh counters.
func TestDailyQuestLogin(t *testing.T) {
	f := newRefineFixture(t, alwaysRate(0), nil)
	f.d.dailyQuests = testQuests()
	now := time.Unix(1_800_000_000, 0)

	f.d.dailyQuestLogin(f.w, f.s, now)
	q := f.s.DailyQuest
	if q == nil || q.Index < 1 || q.Index > 5 || q.LastTime != now.Unix() || q.Counts != [3]int16{} {
		t.Fatalf("first draw = %+v", q)
	}

	q.Counts = [3]int16{1, 1, 0}
	before := *q
	f.d.dailyQuestLogin(f.w, f.s, now.Add(24*time.Hour))
	if *f.s.DailyQuest != before {
		t.Errorf("redrawn within the day: %+v", f.s.DailyQuest)
	}

	f.d.dailyQuestLogin(f.w, f.s, now.Add(24*time.Hour+time.Second))
	if got := f.s.DailyQuest; got.Counts != [3]int16{} || got.LastTime == before.LastTime {
		t.Errorf("next day = %+v, want new draw with zeroed counters", got)
	}
}

func TestDailyQuestLoginWithoutContent(t *testing.T) {
	f := newRefineFixture(t, alwaysRate(0), nil)
	f.d.dailyQuestLogin(f.w, f.s, time.Now())
	if f.s.DailyQuest != nil {
		t.Errorf("quest drawn without content: %+v", f.s.DailyQuest)
	}
}

// Kills of the three faces count up to their quota; the last one pays once
// (MobKilled.cpp:2527-2630).
func TestDailyQuestKills(t *testing.T) {
	f := newRefineFixture(t, alwaysRate(0), nil)
	f.d.dailyQuests = testQuests()
	f.e.Level, f.e.ClassMaster = 300, classMasterMortal
	f.s.DailyQuest = &world.DailyQuest{Index: 1, LastTime: 7}
	exp, coin := f.e.Exp, f.e.Coin

	for _, face := range []int{999, 202, 202, 202, 203} {
		f.d.dailyQuestKill(f.w, f.s, f.e, faceMob(face))
	}
	if got := f.s.DailyQuest.Counts; got != [3]int16{2, 1, 0} {
		t.Fatalf("counts = %v", got)
	}
	if f.e.Coin != coin || f.e.Exp != exp {
		t.Fatal("paid before finishing")
	}

	f.d.dailyQuestKill(f.w, f.s, f.e, faceMob(204))
	if f.s.DailyQuest.Index != 0 || f.s.DailyQuest.LastTime != 7 {
		t.Errorf("state after finishing = %+v", f.s.DailyQuest)
	}
	if f.e.Exp != exp+1000 || f.e.Coin != coin+500 {
		t.Errorf("exp/coin = %d/%d", f.e.Exp-exp, f.e.Coin-coin)
	}
	want := world.Item{Index: 419, Effects: [3]world.Effect{{Effect: 61, Value: 5}}}
	if f.e.Carry[0] != want {
		t.Errorf("reward item = %+v", f.e.Carry[0])
	}

	f.d.dailyQuestKill(f.w, f.s, f.e, faceMob(204))
	if f.e.Coin != coin+500 {
		t.Error("paid twice")
	}
}

// With no free slot the reward waits instead of being lost.
func TestDailyQuestFullInventory(t *testing.T) {
	f := newRefineFixture(t, alwaysRate(0), nil)
	f.d.dailyQuests = testQuests()
	f.s.DailyQuest = &world.DailyQuest{Index: 1, Counts: [3]int16{2, 1, 0}}
	for i := range f.e.Carry {
		f.e.Carry[i] = world.Item{Index: 1}
	}
	f.d.dailyQuestKill(f.w, f.s, f.e, faceMob(204))
	if f.s.DailyQuest.Index != 1 || f.e.Coin != 0 {
		t.Fatalf("paid with a full inventory: %+v coin %d", f.s.DailyQuest, f.e.Coin)
	}
	f.e.Carry[3] = world.Item{}
	f.d.dailyQuestKill(f.w, f.s, f.e, faceMob(999))
	if f.s.DailyQuest.Index != 0 || f.e.Carry[3].Index != 419 {
		t.Errorf("not paid after freeing a slot: %+v %+v", f.s.DailyQuest, f.e.Carry[3])
	}
}

// STRUCT_QUESTDIARIA body (Basedef.h:1237): eight shorts and two longs.
func TestDailyQuestWire(t *testing.T) {
	b := protocol.EncodeDailyQuest(protocol.DailyQuestData{
		Index: 1, Count: [3]int16{2, 3, 4}, Max: [3]int16{5, 6, 7}, Items: 8, Exp: 9, Gold: 10,
	})
	if len(b) != 24 {
		t.Fatalf("len = %d", len(b))
	}
	for i, want := range []uint16{1, 2, 3, 4, 5, 6, 7, 8} {
		if got := binary.LittleEndian.Uint16(b[i*2:]); got != want {
			t.Errorf("short %d = %d, want %d", i, got, want)
		}
	}
	if binary.LittleEndian.Uint32(b[16:]) != 9 || binary.LittleEndian.Uint32(b[20:]) != 10 {
		t.Errorf("rewards = %v", b[16:])
	}
}

// A real monster kill credited to the player advances the quest.
func TestMobKilledCountsDailyQuest(t *testing.T) {
	d, w, _, run := pvpKilledFixture(t, 2185, 2100)
	var counts [3]int16
	run(func(ks, _ *world.Session, killer, _ *world.Entity) {
		d.dailyQuests = testQuests()
		ks.DailyQuest = &world.DailyQuest{Index: 1}
		id := w.SpawnMobAt(world.MobSpawn{Template: faceMob(202).Template, X: 2190, Y: 2100, GenIndex: -1})
		d.mobKilled(w, killer, w.Entity(id))
		counts = ks.DailyQuest.Counts
	})
	if counts != [3]int16{1, 0, 0} {
		t.Errorf("counts = %v, want {1 0 0}", counts)
	}
}
