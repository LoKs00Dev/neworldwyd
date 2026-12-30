package handler

import (
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func fairyTime(index int16, day, hour, minute uint8) world.Item {
	return world.Item{Index: index, Effects: [3]world.Effect{
		{Effect: efWDay, Value: day}, {Effect: efHour, Value: hour}, {Effect: efMin, Value: minute},
	}}
}

// A bare fairy or costume gains its lifetime the first time it is moved
// (_MSG_TradingItem.cpp:275-370).
func TestStampTimedItem(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.Local)
	for index, days := range map[int16]uint8{3900: 3, 3902: 3, 3903: 5, 3908: 7, 3911: 7, 3912: 15, 3913: 30, 3914: 7, 3915: 7} {
		it := world.Item{Index: index}
		stampTimedItem(&it, now)
		want := fairyTime(index, days, 0, 0)
		if index == 3902 || index == 3908 {
			want.Effects[2].Effect = 0
		}
		if it != want {
			t.Errorf("fairy %d = %+v, want %d days", index, it, days)
		}
	}
	costume := world.Item{Index: 4150}
	stampTimedItem(&costume, now)
	until := now.Add(30 * 24 * time.Hour)
	if costume.ExpiresAt != until.Unix() || costume.Effects != itemDateEffects(until) {
		t.Errorf("costume = %+v, want 30 days", costume)
	}
	mount := world.Item{Index: 3987, ExpiresAt: until.Unix()}
	stampTimedItem(&mount, now)
	if mount.ExpiresAt != until.Unix() || mount.Effects != itemDateEffects(until) {
		t.Errorf("mount = %+v, want its deadline printed", mount)
	}
	for _, it := range []world.Item{
		{Index: 3909}, {Index: 3980}, {Index: 4149}, // map, mount, outside the range
		fairyTime(3900, 0, 5, 7),
		{Index: 4150, ExpiresAt: 42},
	} {
		got := it
		stampTimedItem(&got, now)
		if got != it {
			t.Errorf("stamp changed %+v into %+v", it, got)
		}
	}
}

// The legacy countdown freezes at 0 minutes (BASE_CheckFairyDate); fixed here.
func TestFairyMinute(t *testing.T) {
	cases := []struct{ from, want world.Item }{
		{fairyTime(3900, 3, 0, 0), fairyTime(3900, 2, 23, 59)},
		{fairyTime(3900, 1, 1, 0), fairyTime(3900, 1, 0, 59)},
		{fairyTime(3900, 0, 0, 2), fairyTime(3900, 0, 0, 1)},
		{fairyTime(3900, 0, 0, 1), world.Item{}},
		{fairyTime(3900, 0, 0, 0), world.Item{}},
	}
	for _, tc := range cases {
		got := tc.from
		fairyMinute(&got)
		if got != tc.want {
			t.Errorf("fairyMinute(%+v) = %+v, want %+v", tc.from.Effects, got, tc.want)
		}
	}
}

func TestTimedItemExpired(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	dated := func(index int16, at time.Time) world.Item {
		return world.Item{Index: index, Effects: itemDateEffects(at)}
	}
	cases := []struct {
		name string
		it   world.Item
		want bool
	}{
		{"deadline passed", world.Item{Index: 4150, ExpiresAt: now.Unix() - 1}, true},
		{"deadline ahead", world.Item{Index: 4150, ExpiresAt: now.Unix() + 60}, false},
		{"date reached", dated(3980, now), true},
		{"date passed last month", dated(4188, now.AddDate(0, -1, 5)), true},
		{"date ahead", dated(3989, now.AddDate(0, 0, 1)), false},
		{"deadline wins over the printed date", world.Item{Index: 4150, Effects: itemDateEffects(now), ExpiresAt: now.Unix() + 60}, false},
		{"undated mount stays", world.Item{Index: 3980}, false},
		{"other item", dated(1000, now.AddDate(-1, 0, 0)), false},
	}
	for _, tc := range cases {
		if got := timedItemExpired(tc.it, now); got != tc.want {
			t.Errorf("%s: expired = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Once a minute the equipped fairy counts down and expired gear disappears
// (ProcessSecMinTimer.cpp:584-625).
func TestTickTimedEquip(t *testing.T) {
	f := newRefineFixture(t, alwaysRate(0), nil)
	now := time.Now()
	f.e.Equip[fairyEquipSlot] = fairyTime(3900, 0, 1, 0)
	f.e.Equip[costumeEquipSlot] = world.Item{Index: 4150, ExpiresAt: now.Unix() - 1}
	f.e.Equip[mountEquipSlot] = world.Item{Index: 3986, ExpiresAt: now.Unix() + 60}

	f.d.tickTimedEquip(f.w, f.s, f.e, now)

	if f.e.Equip[fairyEquipSlot] != fairyTime(3900, 0, 0, 59) {
		t.Errorf("fairy = %+v", f.e.Equip[fairyEquipSlot])
	}
	if !f.e.Equip[costumeEquipSlot].Empty() {
		t.Error("expired costume still equipped")
	}
	if got := f.e.Equip[mountEquipSlot]; got.Index != 3986 || got.Effects != itemDateEffects(now.Add(time.Minute)) {
		t.Errorf("valid mount = %+v, want it kept with its date printed", got)
	}

	// A fairy equipped before this system gains its lifetime, it is not erased.
	f.e.Equip[fairyEquipSlot] = world.Item{Index: 3913}
	f.d.tickTimedEquip(f.w, f.s, f.e, now)
	if f.e.Equip[fairyEquipSlot] != fairyTime(3913, 30, 0, 0) {
		t.Errorf("bare fairy = %+v, want 30 days", f.e.Equip[fairyEquipSlot])
	}
}

// Moving a bare fairy through the real packet stamps it.
func TestTradingItemStampsFairy(t *testing.T) {
	_, _, conns, run := pvpKilledFixture(t, 2185, 2100)
	run(func(_, _ *world.Session, killer, _ *world.Entity) {
		killer.Carry[0] = world.Item{Index: 3900}
	})
	tradeItemFrame(t, conns[0], world.ItemPlaceCarry, 0, world.ItemPlaceCarry, 1, 0)
	drain(t, conns[0])
	var moved world.Item
	run(func(_, _ *world.Session, killer, _ *world.Entity) { moved = killer.Carry[1] })
	if moved != fairyTime(3900, 3, 0, 0) {
		t.Errorf("moved fairy = %+v, want 3 days", moved)
	}
}

// Fada Prateada/Dourada: the bonuses itemhelp.dat promises (the legacy Source has
// no rule for them), counting down like the other fairies.
func TestSilverGoldFairy(t *testing.T) {
	for _, tc := range []struct {
		index     int16
		exp, drop int32
	}{{itemFadaPrateada, 16, 32}, {itemFadaDourada, 18, 50}} {
		if exp, drop := fairyExpBonus(tc.index), fairyDropBonus(tc.index); exp != tc.exp || drop != tc.drop {
			t.Errorf("fairy %d: exp %d drop %d, want %d %d", tc.index, exp, drop, tc.exp, tc.drop)
		}
		// Transformed by a Flash from a red fairy: the time it had keeps running.
		it := fairyTime(tc.index, 2, 0, 0)
		fairyMinute(&it)
		if it != fairyTime(tc.index, 1, 23, 59) {
			t.Errorf("fairy %d after a minute = %+v", tc.index, it.Effects)
		}
	}
}

// The client labels an item with three effect types "(Impossivel de Refinar)",
// so a red fairy keeps its minutes in an untyped third slot.
func TestRedFairyMinutesUntyped(t *testing.T) {
	old := fairyTime(3905, 0, 1, 0) // stamped before this rule
	fairyMinute(&old)
	want := fairyTime(3905, 0, 0, 59)
	want.Effects[2].Effect = 0
	if old != want {
		t.Fatalf("converted = %+v", old.Effects)
	}
	fairyMinute(&old)
	if old.Effects[2] != (world.Effect{Value: 58}) {
		t.Errorf("untyped minutes = %+v", old.Effects)
	}
	// A golden fairy made before the slot was typed again is repaired.
	gold := old
	gold.Index = itemFadaDourada
	fairyMinute(&gold)
	if gold.Effects[2] != (world.Effect{Effect: efMin, Value: 57}) {
		t.Errorf("golden from red = %+v", gold.Effects)
	}
}

// One Flash per red fairy: the silver or gold one it becomes is no longer
// refinable for the client, and a second Flash is refused and kept.
func TestFlashOnlyOnce(t *testing.T) {
	f := newRefineFixture(t, alwaysRate(0), nil)
	red := fairyTime(3908, 2, 0, 0)
	red.Effects[2].Effect = 0
	f.e.Equip[fairyEquipSlot] = red
	f.e.Carry[0] = world.Item{Index: itemFlashDourado}
	f.e.Carry[1] = world.Item{Index: itemFlashPrateado}

	f.d.useFairyFlash(f.w, f.s, f.e, 0)
	if got := f.e.Equip[fairyEquipSlot]; got != fairyTime(itemFadaDourada, 2, 0, 0) {
		t.Fatalf("after the Flash = %+v", got)
	}
	f.d.useFairyFlash(f.w, f.s, f.e, 1)
	if f.e.Equip[fairyEquipSlot].Index != itemFadaDourada || f.e.Carry[1].Empty() {
		t.Error("a second Flash was accepted")
	}
}
