package handler

import (
	"errors"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
)

// TestGMReloadFileSwapsRates covers "+set reloadfile" (imple.cpp:251): a good
// read replaces every rate table, a failed read leaves them untouched.
func TestGMReloadFileSwapsRates(t *testing.T) {
	d, w, s, _ := startOnePlayer(t)
	runInLoop(t, w, func() {
		oldQuests, oldSanc := d.questRates, d.sancRate

		d.reloadRateSet = func() (*RateSet, error) { return nil, errors.New("boom") }
		d.runLegacyGM(w, s, "set reloadfile")
		if d.questRates != oldQuests || d.sancRate != oldSanc {
			t.Fatal("a failed reload changed the rate tables")
		}

		fresh := &RateSet{
			Comp:     d.compRate,
			Sanc:     content.DefaultSancRate(),
			Quests:   content.DefaultQuestRates(),
			Families: map[protocol.Type]CombineFamily{protocol.MsgCombineItem: {Name: "reloaded"}},
		}
		d.reloadRateSet = func() (*RateSet, error) { return fresh, nil }
		d.runLegacyGM(w, s, "set reloadfile")
		if d.questRates != fresh.Quests || d.sancRate != fresh.Sanc {
			t.Fatal("reload did not install the new rate tables")
		}
		if d.combineFamilies[protocol.MsgCombineItem].Name != "reloaded" {
			t.Fatal("reload did not replace the combine families")
		}
	})
}

// TestGMDropRate covers "+set droprate <percent>": valid values stick, invalid
// ones keep the old rate.
func TestGMDropRate(t *testing.T) {
	d, w, s, _ := startOnePlayer(t)
	runInLoop(t, w, func() {
		d.runLegacyGM(w, s, "set droprate 250")
		if d.dropRatePct != 250 {
			t.Fatalf("dropRatePct = %d, want 250", d.dropRatePct)
		}
		for _, bad := range []string{"set droprate 0", "set droprate 99999", "set droprate -5"} {
			d.runLegacyGM(w, s, bad)
			if d.dropRatePct != 250 {
				t.Fatalf("%q changed dropRatePct to %d", bad, d.dropRatePct)
			}
		}
	})
}

// TestDropRateHalvedWhileKefraAlive: ExpEvents.KefraLive is the legacy name for
// "defeated", so the drop rate is halved until the Kefra dies, on top of the GM rate.
func TestDropRateHalvedWhileKefraAlive(t *testing.T) {
	d := New(Config{})
	for _, tt := range []struct {
		gm       int
		defeated bool
		want     int
	}{
		{0, true, 100}, {0, false, 50}, {200, true, 200}, {200, false, 100}, {1, false, 1},
	} {
		d.dropRatePct, d.expEvents.KefraLive = tt.gm, tt.defeated
		if got := d.effectiveDropRatePct(); got != tt.want {
			t.Errorf("gm=%d defeated=%v: got %d, want %d", tt.gm, tt.defeated, got, tt.want)
		}
	}
}
