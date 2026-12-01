package handler

import (
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestGuildWarWeek(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(481))
	c := enterWorld(t, addr)
	defer c.Close()

	runInLoop(t, w, func() {
		s, e := w.SessionByName("Hero")
		d.guildStateLoad = true
		d.guildWar = guildWar{}
		d.guildZones[0].ChargeGuild = 10
		d.guildZones[0].ChallengeGuild = 20
		d.guildZones[0].ChallengeMoney = 300
		d.guildZones[1].ChargeGuild = 20
		d.guildZones[2].ChargeGuild = 20
		d.guildZones[3].ChargeGuild = 20
		d.guildZones[3].ChallengeGuild = 30 // Nippleheim is never decided
		d.guildZones[3].Victory = 2
		e.Guild, e.ClassMaster, e.Level = 20, classMasterMortal, 50
		w.SetEntityPos(s.Conn, 2090, 2090) // inside Armia

		// December 2026: day 5 is a Saturday, day 6 a Sunday.
		for _, step := range []struct {
			day, hour, minute int
			mode              uint8
		}{
			{5, 12, 0, 5}, {6, 19, 0, 0}, {6, 20, 0, 1}, {6, 20, 2, 1}, {6, 20, 3, 2},
			{6, 20, 5, 2}, {6, 20, 6, 3}, {6, 20, 20, 3}, {6, 20, 21, 4}, {7, 20, 30, 4}, {12, 0, 0, 5},
		} {
			d.now = func() time.Time {
				return time.Date(2026, 12, step.day, step.hour, step.minute, 0, 0, time.UTC)
			}
			d.tickCount = weatherTickPeriod
			d.tickGuildWar(w)
			if d.guildWar.mode != step.mode {
				t.Fatalf("day %d %02d:%02d: mode %d, want %d", step.day, step.hour, step.minute, d.guildWar.mode, step.mode)
			}
			if step.minute == 3 && (e.X < 220 || e.X > 236 || e.Y < 212 || e.Y > 236) {
				t.Errorf("challenger not summoned to the war spawn: %d,%d", e.X, e.Y)
			}
		}

		z := d.guildZones[0]
		if z.ChargeGuild != 20 || z.Victory != 0 || z.ChallengeGuild != 0 || z.ChallengeMoney != 0 {
			t.Errorf("Armia after the war: %+v", z)
		}
		if got := d.guildZones[3]; got.ChargeGuild != 20 || got.ChallengeGuild != 0 {
			t.Errorf("Nippleheim: %+v", got)
		}
		if d.guildZones[4].ChargeGuild != 20 {
			t.Errorf("Noatum champion = %d, want the owner of all four cities", d.guildZones[4].ChargeGuild)
		}
		if e.X >= 128 && e.X <= 256 && e.Y >= 128 && e.Y <= 256 {
			t.Errorf("survivor left in the war area: %d,%d", e.X, e.Y)
		}
	})
}

func TestGuildWarForcedMode(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(481))
	c := enterWorld(t, addr)
	defer c.Close()

	runInLoop(t, w, func() {
		s, _ := w.SessionByName("Hero")
		d.guildStateLoad = true
		d.now = func() time.Time { return time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC) } // Wednesday
		d.guildZones[0].Victory = 1
		for _, tc := range []struct {
			arg  string
			mode uint8
		}{{"1", 1}, {"2", 2}, {"3", 3}, {"4", 4}, {"5", 5}, {"0", 0}} {
			d.runLegacyGM(w, s, "weekmode "+tc.arg)
			for range 2 { // a forced mode holds
				d.tickCount = weatherTickPeriod
				d.tickGuildWar(w)
			}
			if d.guildWar.mode != tc.mode {
				t.Fatalf("weekmode %s: mode %d", tc.arg, d.guildWar.mode)
			}
		}
		if d.guildZones[0].Victory != 2 {
			t.Errorf("uncontested victory = %d, want 2", d.guildZones[0].Victory)
		}
		d.runLegacyGM(w, s, "weekmode")
		if d.guildWar.forced {
			t.Error("weekmode without a number must return to the weekly calendar")
		}
	})
}

func TestGuildChallenge(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(481))
	c := enterWorld(t, addr)
	defer c.Close()

	runInLoop(t, w, func() {
		s, e := w.SessionByName("Hero")
		tmpl := npcTemplate(t, "Kingdom_Broker")
		tmpl[17] = 6 // MOB.Merchant 6+zone
		npc := w.SpawnMob(tmpl, 6, 6)
		if npc < 0 {
			t.Fatal("spawn failed")
		}
		w.Entity(npc).Level = 0 // the NPC's level names the zone
		w.SetEntityPos(s.Conn, 5, 5)
		d.guildWar = guildWar{started: true, mode: 5}
		d.guildZones[0] = world.GuildZone{ChargeGuild: 10}
		e.Guild, e.GuildLevel, e.Citizen = 20, guildLeaderLevel, uint8(d.serverIndex+1)
		w.SetGuildName(20, "Dragoes")
		w.SetGuildFame(20, 150)

		d.challange(w, s, protocol.Header{}, protocol.EncodeStandardParm(int32(npc)))
		if w.SentOfType(s, protocol.MsgReqChallange) != 1 {
			t.Fatal("mode 5 must ask the client to confirm the challenge")
		}
		confirm := func() {
			d.challangeConfirm(w, s, protocol.Header{}, protocol.EncodeStandardParm2(int32(npc), 0))
		}
		d.guildWar.mode = 4
		confirm()
		if d.guildZones[0].ChallengeGuild != 0 {
			t.Fatal("challenge accepted outside the application window")
		}
		d.guildWar.mode = 5
		confirm()
		gi, _ := w.GuildInfo(20)
		if z := d.guildZones[0]; z.ChallengeGuild != 20 || z.ChallengeMoney != 150 || gi.Fame != 50 {
			t.Fatalf("challenge: zone %+v fame %d", z, gi.Fame)
		}
		confirm() // 50 fame left: refused
		if gi, _ = w.GuildInfo(20); gi.Fame != 50 {
			t.Errorf("fame charged without the minimum: %d", gi.Fame)
		}

		// The champion's leader collects the tax: gold below one billion, bars above.
		d.guildWar.mode = 4
		e.Guild, e.Coin = 10, 1000
		d.guildZones[0].TaxVault = 500
		d.challange(w, s, protocol.Header{}, protocol.EncodeStandardParm(int32(npc)))
		if e.Coin != 1500 || d.guildZones[0].TaxVault != 0 {
			t.Errorf("gold tax: coin %d vault %d", e.Coin, d.guildZones[0].TaxVault)
		}
		e.Carry = [world.MaxCarry]world.Item{}
		d.guildZones[0].TaxVault = 2_500_000_000
		d.challange(w, s, protocol.Header{}, protocol.EncodeStandardParm(int32(npc)))
		if e.Carry[0].Index != guildTaxBar || e.Carry[1].Index != guildTaxBar || e.Carry[2].Index != 0 || d.guildZones[0].TaxVault != 500_000_000 {
			t.Errorf("bar tax: carry %v vault %d", e.Carry[:3], d.guildZones[0].TaxVault)
		}
	})
}
