package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestCupomReward(t *testing.T) {
	tests := []struct {
		src  int16
		rd   int
		want world.Item
	}{
		{3219, 0, plainItem(5110)},
		{3219, 2, plainItem(5110)},
		{3219, 3, plainItem(5124)},
		{3219, 21, plainItem(5131)},
		{3219, 72, plainItem(5120)},
		{3219, 77, plainItem(5120)},
		{3219, 86, plainItem(5123)},
		{3219, 87, stackedItem(3219, 3)},
		{3219, 99, stackedItem(3219, 3)},
		{3210, 49, plainItem(1740)},
		{3210, 50, plainItem(1741)},
		{3211, 75, plainItem(1763)},
		{3212, 24, plainItem(5334)},
		{3213, 74, plainItem(1506)},
		{3216, 99, plainItem(1659)},
		{3217, 0, cupomMount(2388)},
		{3217, 50, cupomMount(2387)},
		{3218, 14, stackedItem(2400, 20)},
		{3218, 29, stackedItem(2411, 20)},
		{3218, 64, stackedItem(2400, 10)},
		{3218, 65, stackedItem(2411, 10)},
	}
	for _, tc := range tests {
		got, ok := cupomReward(tc.src, tc.rd)
		if !ok || got != tc.want {
			t.Errorf("cupomReward(%d, %d) = %+v, %v; want %+v", tc.src, tc.rd, got, ok, tc.want)
		}
	}
	// Every table must cover the whole draw with increasing bounds.
	for src, tiers := range cupomRewards {
		for i := range tiers {
			if i > 0 && tiers[i].below <= tiers[i-1].below {
				t.Errorf("%d: bounds not increasing at %d", src, i)
			}
		}
		if tiers[len(tiers)-1].below != 100 {
			t.Errorf("%d: table ends at %d", src, tiers[len(tiers)-1].below)
		}
	}
	if isCupom(4007) {
		t.Error("4007 (Guarda Real chest) has no legacy use handler")
	}
}

func TestUseCupomConsumesAndGrants(t *testing.T) {
	addr, d, w := startCartaServer(t, false)
	c := enterWorldAs(t, addr, "tester")
	defer c.Close()
	drainWaterClient(c)
	runInLoop(t, w, func() {
		e := w.Entity(1)
		for i := range e.Carry {
			e.Carry[i] = world.Item{}
		}
		e.Carry[0] = stackedItem(3211, 2)
		d.useCupom(w, w.Session(1), e, 0)
		if itemAmount(e.Carry[0]) != 1 || e.Carry[0].Index != 3211 {
			t.Errorf("coupon stack after use: %+v", e.Carry[0])
		}
		if got := e.Carry[1].Index; got < 1760 || got > 1763 {
			t.Errorf("reward = %+v", e.Carry[1])
		}
	})
}
