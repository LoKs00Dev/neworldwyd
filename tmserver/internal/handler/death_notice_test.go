package handler

import (
	"fmt"
	"testing"
)

// TestDeathExpNotice: the EXP-loss line is the legacy panel text, and a
// protected mortal is told it lost nothing (MobKilled.cpp:3258-3266).
func TestDeathExpNotice(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, tradeDB())
	c := enterWorldAs(t, addr, "tester")
	defer c.Close()
	for _, tc := range []struct {
		name  string
		level int32
		loss  int64
		want  string
	}{
		{"loss", 50, 1234, fmt.Sprintf(msgLoseExp, 1234)},
		{"protected mortal", 34, 0, msgBelowFreeExp},
	} {
		runInLoop(t, w, func() {
			s, e := w.SessionByName("Hero")
			e.Level, e.ClassMaster = tc.level, classMasterMortal
			d.sendDeathExpNotice(w, s, e, tc.loss)
		})
		expectPanel(t, c, tc.want)
	}
}
