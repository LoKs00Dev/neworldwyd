package handler

import "testing"

// +set champ / +set chall <zone> <guild> (imple.cpp:1052-1081).
func TestLegacyGMGuildZone(t *testing.T) {
	d, w, s, _ := startOnePlayer(t)
	runInLoop(t, w, func() {
		for _, line := range []string{"set champ 1 3", "set chall 1 7", "set champ 9 4", "set chall -1 4"} {
			d.runLegacyGM(w, s, line)
		}
		if z := d.guildZones[1]; z.ChargeGuild != 3 || z.ChallengeGuild != 7 {
			t.Errorf("zone 1 = %+v, want champion 3 challenger 7", z)
		}
		for i, z := range d.guildZones {
			if z.ChargeGuild == 4 || z.ChallengeGuild == 4 {
				t.Errorf("out-of-range zone changed zone %d: %+v", i, z)
			}
		}
	})
}
