package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Items stuck in cargo slots 126/127 move into the first grid cell that holds
// their shape after a cargo move (_MSG_TradingItem.cpp:428-470).
func TestRescueCargoOverflow(t *testing.T) {
	d := New(Config{ItemGrids: map[int]int{2000: 5, 2001: 0}}) // 5 = 2x2
	var c [world.MaxCargo]world.Item
	c[1] = world.Item{Index: 2001}
	c[126] = world.Item{Index: 2000}
	c[127] = world.Item{Index: 2001}

	got := d.rescueCargoOverflow(&c)

	// 2x2 skips cell 0 (would cover cell 1) and lands on 2; the second overflow
	// slot is only tried after it, so the 1x1 takes 4 (legacy loop order).
	if c[4].Index != 2001 || c[2].Index != 2000 || !c[126].Empty() || !c[127].Empty() || len(got) != 2 {
		t.Fatalf("slots 4=%d 2=%d 126=%d 127=%d moved=%v", c[4].Index, c[2].Index, c[126].Index, c[127].Index, got)
	}
}

// A full grid leaves the overflow item where it is.
func TestRescueCargoOverflowFull(t *testing.T) {
	d := New(Config{})
	var c [world.MaxCargo]world.Item
	for i := range cargoGridW * cargoGridH {
		c[i] = world.Item{Index: 1}
	}
	c[126] = world.Item{Index: 2}
	if got := d.rescueCargoOverflow(&c); len(got) != 0 || c[126].Index != 2 {
		t.Fatalf("moved %v, slot 126 = %d", got, c[126].Index)
	}
}

// +set ev* drives the global event drop (imple.cpp:940-1020).
func TestGMSetEvent(t *testing.T) {
	d, w, s, _ := startOnePlayer(t)
	runInLoop(t, w, func() {
		w.SetWorldEventConfig(world.EventConfig{})
		d.runLegacyGM(w, s, "set evon 1") // refused: nothing configured yet
		if w.WorldEventConfig().Enabled {
			t.Error("evon accepted without item/rate/range")
		}
		for _, line := range []string{
			"set evitem 413", "set evrate 10", "set evstart 5", "set evend 50",
			"set evindex 1", "set evnotice 1", "set evon 1", "set evdelete 1",
		} {
			d.runLegacyGM(w, s, line)
		}
		want := world.EventConfig{
			Enabled: true, ItemIndex: 413, Rate: 10, StartIndex: 5, CurrentIndex: 5, EndIndex: 50,
			Indexed: true, NoticeEnabled: true, LocalSerial: true,
		}
		if got := w.WorldEventConfig(); got != want {
			t.Errorf("config = %+v, want %+v", got, want)
		}
		if !d.eventDelete {
			t.Error("evdelete not set")
		}
	})
}

// +set evdelete removes the event items 470..500 from what a login loads; the
// last carry slot is outside the legacy loop (ProcessDBMessage.cpp:450, :730).
func TestDeleteEventItems(t *testing.T) {
	items := []world.Item{{Index: 469}, {Index: 470}, {Index: 500}, {Index: 501}}
	deleteEventItems(items)
	if items[0].Index != 469 || !items[1].Empty() || !items[2].Empty() || items[3].Index != 501 {
		t.Fatalf("items = %+v", items)
	}
}

// A Pergaminho_de_Quest on the ground keeps the default height (GetFunc.cpp:1355).
func TestQuestScrollGroundHeight(t *testing.T) {
	d := New(Config{})
	gi := &world.GroundItem{Item: world.Item{Index: 5700}, State: world.StateOpen}
	if got := d.createItemBody(gi)[16]; got != createItemHeight {
		t.Fatalf("height = %d, want %d", got, uint8(createItemHeight))
	}
}
