package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestStampGuildItem(t *testing.T) {
	member := &world.Entity{Guild: 0x0123, GuildLevel: 0}
	master := &world.Entity{Guild: 0x0123, GuildLevel: 9}
	master.Equip[12] = world.Item{Index: 528} // sub-guild 3

	it := world.Item{Index: 508}
	if stampGuildItem(&it, member) {
		t.Fatal("rankless member bought a guild medal")
	}
	it = world.Item{Index: 527}
	low := &world.Entity{Guild: 1, GuildLevel: 1}
	if stampGuildItem(&it, low) {
		t.Fatal("rank 1 bought a vice-leader medal")
	}
	it = world.Item{Index: 508}
	if !stampGuildItem(&it, master) {
		t.Fatal("master refused")
	}
	if itemGuild(it) != 0x0123 || it.Index != 534 || it.Effects[2].Effect != 85 || it.Effects[2].Value != 3 {
		t.Fatalf("stamp = %+v guild=%#x", it, itemGuild(it))
	}
	plain := world.Item{Index: 400}
	if !stampGuildItem(&plain, member) || plain.Effects != ([3]world.Effect{}) {
		t.Fatal("ordinary item touched")
	}
}

func TestStampMasterMedal(t *testing.T) {
	d, w, _ := startCityTax(t)
	runInLoop(t, w, func() {
		d.medalSerial = 0x0102
		it := world.Item{Index: itemMasterMedal}
		d.stampMasterMedal(w, &it)
		if itemGuild(it) != 0x0102 || it.Effects[2].Effect != efMedalRandom {
			t.Fatalf("stamp = %+v", it)
		}
		if d.medalSerial != 0 {
			t.Fatal("serial not consumed")
		}
	})
}
