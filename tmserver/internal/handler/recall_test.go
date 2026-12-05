package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
)

// TestRecallDestinations covers DoRecall (Server.cpp:8499-8530) and the RvR
// capital destinations of _MSG_Restart.
func TestRecallDestinations(t *testing.T) {
	d, w, s, e := startOnePlayer(t)
	cases := []struct {
		name    string
		level   int32
		guild   uint16
		clan    uint8
		x, y    int16
		restart bool
		want    duelBox
	}{
		{"last city", 50, 0, 0, 100, 100, false, duelBox{2494, 1707, 2508, 1721}},
		{"guild owning a zone", 50, 7, 0, 100, 100, false, duelBox{2458, 1974, 2462, 1978}},
		{"newbie mortal beats the guild", 34, 7, 0, 100, 100, false, duelBox{2109, 2039, 2113, 2043}},
		{"red kingdom restart in RvR", 50, 0, 7, 1100, 2000, true, duelBox{1061, 2129, 1063, 2131}},
		{"blue kingdom restart in RvR", 50, 0, 8, 1100, 2000, true, duelBox{1237, 1966, 1239, 1968}},
		{"kingdom restart outside RvR", 50, 0, 7, 100, 100, true, duelBox{2494, 1707, 2508, 1721}},
	}
	for _, tc := range cases {
		runInLoop(t, w, func() {
			d.guildStateLoad = true
			d.guildZones[2].ChargeGuild = 7 // Erion
			e.ClassMaster, e.Level, e.Guild, e.Clan, e.LastCity = classMasterMortal, tc.level, tc.guild, tc.clan, 1
			w.SetEntityPos(s.Conn, tc.x, tc.y)
			if tc.restart {
				d.restart(w, s, protocol.Header{}, nil)
			} else {
				d.recall(w, s, e)
			}
			if !tc.want.contains(e.X, e.Y) {
				t.Errorf("%s: landed at %d,%d, want %+v", tc.name, e.X, e.Y, tc.want)
			}
		})
	}
}
