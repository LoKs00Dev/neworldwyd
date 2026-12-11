package handler

import (
	"testing"
	"time"
)

// One Battle Royale round in the Coliseum arena (GuildProcess,
// Server.cpp:6849-6938).
func TestBattleRoyaleRound(t *testing.T) {
	d, w, s, e := startOnePlayer(t)
	minute := 0
	d.now = func() time.Time { return time.Date(2026, 12, 8, battleRoyaleHour, minute, 0, 0, time.Local) }
	arenaX, arenaY := int16(2620), int16(1720)

	runInLoop(t, w, func() {
		w.SetEntityPos(s.Conn, arenaX, arenaY)
		d.tickBattleRoyale(w)
		if d.royale.state != 0 {
			t.Errorf("without a reward item the event ran: state %d", d.royale.state)
		}

		d.royale.item = 412
		e.Level, e.Guild, e.HP = 50, 3, 1000
		d.tickBattleRoyale(w)
		if d.royale.state != 1 {
			t.Errorf("minute 0: state = %d, want 1", d.royale.state)
		}
		if m := d.createMobFrom(e, 0); m.Name != royaleMask || m.Guild != 0 {
			t.Errorf("masked mob = %q guild %d, want the mask and 0", m.Name, m.Guild)
		}
		if sc := d.computeScore(e); sc.Guild != 0 {
			t.Errorf("score guild = %d, want 0", sc.Guild)
		}
		if got := string(d.royaleCensor(e, []byte("ola amigos"))); got != "??????igos" {
			t.Errorf("censored chat = %q", got)
		}
		e.Level = 150 // round 0 is for levels below 100
		if !d.royaleLevelGuard(w, s, e, arenaX, arenaY) {
			t.Error("level 150 was let into the first round")
		}

		minute = 5
		d.tickBattleRoyale(w)
		if d.royale.state != 2 {
			t.Errorf("minute 5: state = %d, want 2", d.royale.state)
		}
		minute = 13
		d.tickBattleRoyale(w)
		if d.royale.state != 3 {
			t.Errorf("minute 13: state = %d, want 3", d.royale.state)
		}
		if gi := w.GroundItemAt(2621, 1726); gi == nil || gi.Item.Index != 412 {
			t.Errorf("reward not on the altar: %+v", gi)
		}
		minute = 14
		d.tickBattleRoyale(w)
		if d.royale.state != 0 {
			t.Errorf("minute 14: state = %d, want 0", d.royale.state)
		}
		w.SetEntityPos(s.Conn, arenaX, arenaY)
		if m := d.createMobFrom(e, 0); m.Name == royaleMask {
			t.Error("name still masked after the round")
		}
	})
}
