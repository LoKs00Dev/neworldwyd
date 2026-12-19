package handler

import (
	"bytes"
	"net"
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Defeating Kefra announces the killer's guild (_SN_End_Khepra); a guildless
// killer is announced by nick (user's choice; the legacy printed "CdK").
func TestKefraDefeatNotice(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	runInLoop(t, w, func() {
		s, _ := w.SessionByName("Hero")
		st, _ := w.KefraState()
		st.Defeated = false
		w.SetKefraState(st)
		d.kefraMobKilled(w, &world.Entity{GenIndex: world.KefraBossGenIndex}, w.Entity(s.Conn))
	})
	expectText(t, c, "Hero derrotou Kefra!")
	expectText(t, c, kefraDeadPanel) // the client forgets the boss, so the portal box opens
	runInLoop(t, w, func() {
		st, _ := w.KefraState()
		if st.DefeatNotice != "Hero derrotou Kefra!." {
			t.Errorf("saved notice = %q", st.DefeatNotice)
		}
		// The weekly respawn forgets the winner.
		if st = d.advanceKefraSchedule(w, st, time.Unix(st.NextSpawnUnix, 0)); st.DefeatNotice != "" {
			t.Errorf("notice kept after respawn: %q", st.DefeatNotice)
		}
	})
}

// While Kefra stays defeated, entering the world repeats who defeated it
// (ProcessDBMessage.cpp:1179).
func TestKefraDefeatNoticeOnLogin(t *testing.T) {
	addr, _, w, _ := startKefraServer(t, perzenDB(0))
	runInLoop(t, w, func() {
		w.SetKefraState(world.KefraState{
			Defeated: true, DefeatNotice: "A guilda Alfa derrotou Kefra!.",
			NextSpawnUnix: time.Now().Add(24 * time.Hour).Unix(), Revision: 1,
		})
	})
	c := enterWorldKeepLogin(t, addr)
	defer c.Close()
	expectText(t, c, "A guilda Alfa derrotou Kefra!")
}

func expectText(t *testing.T, c net.Conn, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, payload, ok := readMaybeHeaderRaw(t, c); ok && bytes.Contains(payload, []byte(want)) {
			return
		}
	}
	t.Fatalf("no message containing %q", want)
}

// The boss hands one random Carry item per mob in the hall to the last hitter
// (MobKilled.cpp:1494-1509).
func TestKefraBossLootGoesToKiller(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	runInLoop(t, w, func() {
		s, _ := w.SessionByName("Hero")
		killer := w.Entity(s.Conn)
		w.SpawnMob(npcTemplate(t, "Ajudante"), 2350, 3920)
		boss := &world.Entity{}
		for i := range boss.Carry {
			boss.Carry[i] = world.Item{Index: 412}
		}
		before := 0
		for _, it := range killer.Carry {
			if it.Index == 412 {
				before++
			}
		}
		d.kefraBossLoot(w, boss, killer)
		got := 0
		for _, it := range killer.Carry {
			if it.Index == 412 {
				got++
			}
		}
		if got != before+1 {
			t.Errorf("loot items = %d, want %d", got, before+1)
		}
	})
}
