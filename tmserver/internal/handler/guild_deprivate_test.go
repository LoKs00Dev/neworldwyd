package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
)

func TestDeprivateRanks(t *testing.T) {
	tests := []struct {
		name                    string
		actorLevel, targetLevel uint8
		targetGuild             uint16
		expelled                bool
	}{
		{"leader expels member", 9, 0, 5, true},
		{"leader expels sub", 9, 7, 5, true},
		{"sub expels member", 7, 3, 5, true},
		{"sub cannot expel sub", 8, 6, 5, false},
		{"member rank cannot expel", 3, 1, 5, false},
		{"equal rank refused", 9, 9, 5, false},
		{"other guild untouched", 9, 0, 6, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			addr, d, w := startCartaServer(t, false)
			a := enterWorldAs(t, addr, "tester")
			defer a.Close()
			b := enterWorldAs(t, addr, "tradeb")
			defer b.Close()
			drainWaterClient(a)
			drainWaterClient(b)
			runInLoop(t, w, func() {
				actor, target := w.Entity(1), w.Entity(2)
				actor.Guild, actor.GuildLevel = 5, tc.actorLevel
				target.Guild, target.GuildLevel = tc.targetGuild, tc.targetLevel
				d.deprivate(w, w.Session(1), protocol.Header{}, protocol.EncodeStandardParm(2))
				if got := target.Guild == 0; got != tc.expelled {
					t.Errorf("expelled = %v (guild %d level %d)", got, target.Guild, target.GuildLevel)
				}
				if tc.expelled && target.GuildLevel != 0 {
					t.Error("level not cleared")
				}
				if actor.Guild != 5 {
					t.Error("actor lost guild")
				}
			})
		})
	}
}

func TestDeprivateOfflineTarget(t *testing.T) {
	addr, d, w := startCartaServer(t, false)
	a := enterWorldAs(t, addr, "tester")
	defer a.Close()
	drainWaterClient(a)
	runInLoop(t, w, func() {
		w.Entity(1).Guild, w.Entity(1).GuildLevel = 5, 9
		for _, target := range []int32{0, -1, 2, 5000} {
			d.deprivate(w, w.Session(1), protocol.Header{}, protocol.EncodeStandardParm(target))
		}
	})
}

func TestOdin2AndDeprivateRouted(t *testing.T) {
	d := New(Config{})
	for _, ty := range []protocol.Type{protocol.MsgCombineItemOdin2, protocol.MsgDeprivate} {
		if d.routes[ty] == nil {
			t.Errorf("%#x not routed", uint16(ty))
		}
	}
}
