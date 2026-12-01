package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestMountAbsorbAndHunger(t *testing.T) {
	f := newRefineFixture(t, alwaysRate(100), nil)
	f.e.Equip[mountEquipSlot] = world.Item{Index: 2365}
	setMountHP(&f.e.Equip[mountEquipSlot], 1000)
	f.e.Equip[mountEquipSlot].Effects[2].Effect = 10

	if rider, loss := mountAbsorb(f.e, 100); rider != 75 || loss != 25 {
		t.Fatalf("mountAbsorb(100) = %d,%d want 75,25", rider, loss)
	}
	f.d.processAdultMount(f.w, f.s, f.e, 25)
	if hp := mountHP(f.e.Equip[mountEquipSlot]); hp != 975 {
		t.Fatalf("mount hp = %d, want 975", hp)
	}

	f.d.tickMountFeed(f.w, f.s, f.e) // 10 -> 6
	f.d.tickMountFeed(f.w, f.s, f.e) // 6 -> 2
	if feed := f.e.Equip[mountEquipSlot].Effects[2].Effect; feed != 2 {
		t.Fatalf("feed = %d, want 2", feed)
	}
	f.d.tickMountFeed(f.w, f.s, f.e) // 2-4 <= 1: dies of hunger
	if hp, feed := mountHP(f.e.Equip[mountEquipSlot]), f.e.Equip[mountEquipSlot].Effects[2].Effect; hp != 0 || feed != 0 {
		t.Fatalf("starved mount hp=%d feed=%d, want 0,0", hp, feed)
	}
	if rider, loss := mountAbsorb(f.e, 100); rider != 100 || loss != 0 {
		t.Fatalf("dead mount still absorbs: %d,%d", rider, loss)
	}
}
