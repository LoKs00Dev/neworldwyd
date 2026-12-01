package handler

import (
	"slices"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestHourlyLottery: on the 3700 s beat one online player gets a prize coupon in
// the first free cargo slot below the last eight and everyone hears about it.
func TestHourlyLottery(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(481))
	c := enterWorld(t, addr)
	defer c.Close()

	tests := []struct {
		name  string
		tick  int
		taken int // cargo slots already occupied, from slot 0
		slot  int // expected prize slot, -1 = no prize
	}{
		{name: "off the beat", tick: lotteryPeriod - 1, slot: -1},
		{name: "first free slot", tick: lotteryPeriod, taken: 2, slot: 2},
		{name: "last eight slots stay free", tick: 2 * lotteryPeriod, taken: world.MaxCargo - 8, slot: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				s, _ := w.SessionByName("Hero")
				d.lottery = lotteryState{enabled: true}
				cargo := &world.CargoState{}
				for i := range tt.taken {
					cargo.Items[i] = world.Item{Index: 1}
				}
				w.SetCargo(s.AccountID, cargo)
				before := *cargo
				shouts := w.SentOfType(s, protocol.MsgMagicTrumpet)
				d.tickCount = tt.tick
				d.tickLottery(w)
				if tt.slot < 0 {
					if cargo.Items != before.Items || w.SentOfType(s, protocol.MsgMagicTrumpet) != shouts {
						t.Error("prize handed out")
					}
					return
				}
				if got := cargo.Items[tt.slot].Index; !slices.Contains(lotteryDefaultPrizes, got) {
					t.Errorf("cargo[%d] = %d, want one of %v", tt.slot, got, lotteryDefaultPrizes)
				}
				if w.SentOfType(s, protocol.MsgMagicTrumpet) != shouts+1 {
					t.Error("winner not announced")
				}
			})
		})
	}
}

// TestGMLottery: the draw boots disabled; /gm sorteio switches it on and off and
// replaces the prize list, refusing unknown items without touching the list.
func TestGMLottery(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(481))
	c := enterWorld(t, addr)
	defer c.Close()

	runInLoop(t, w, func() {
		s, _ := w.SessionByName("Hero")
		d.itemNames = map[int]string{412: "Poeira", 413: "Lac"}
		draw := func() int16 {
			cargo := &world.CargoState{}
			w.SetCargo(s.AccountID, cargo)
			d.tickCount = lotteryPeriod
			d.tickLottery(w)
			return cargo.Items[0].Index
		}
		if got := draw(); got != 0 {
			t.Errorf("disabled by default, drew %d", got)
		}

		d.runGMCommand(w, s, []byte("sorteio on"))
		if got := draw(); got != 0 {
			t.Errorf("player enabled the draw, drew %d", got)
		}

		s.AccessLevel = world.AccessModerator
		d.runGMCommand(w, s, []byte("sorteio on"))
		if got := draw(); !slices.Contains(lotteryDefaultPrizes, got) {
			t.Errorf("enabled: drew %d, want a default prize", got)
		}

		d.runGMCommand(w, s, []byte("sorteio premios 412"))
		if got := draw(); got != 412 {
			t.Errorf("custom prize: drew %d, want 412", got)
		}
		for _, bad := range []string{
			"sorteio premios", "sorteio premios abc", "sorteio premios 0",
			"sorteio premios 413 999", "sorteio premios 65948", // 65948 wraps to 412 as int16
			"sorteio premios 413 413 413 413 413 413 413 413 413 413 413",
		} {
			d.runGMCommand(w, s, []byte(bad))
			if got := draw(); got != 412 {
				t.Errorf("%q changed the prizes: drew %d", bad, got)
			}
		}

		d.runGMCommand(w, s, []byte("sorteio premios padrao"))
		if got := draw(); !slices.Contains(lotteryDefaultPrizes, got) {
			t.Errorf("reset: drew %d, want a default prize", got)
		}

		replies := w.SentOfType(s, protocol.MsgMessagePanel)
		d.runGMCommand(w, s, []byte("sorteio"))
		if w.SentOfType(s, protocol.MsgMessagePanel) != replies+1 {
			t.Error("status not answered")
		}

		d.runGMCommand(w, s, []byte("sorteio off"))
		if got := draw(); got != 0 {
			t.Errorf("disabled again, drew %d", got)
		}
	})
}
