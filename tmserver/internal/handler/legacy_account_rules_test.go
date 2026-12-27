package handler

import (
	"log/slog"
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Without the numeric PIN the legacy refuses to create, delete and enter a
// character, and to change the PIN (DBSrv/CFileDB.cpp:892, 1053, 1318, 1390-1395).
func TestCharacterActionsNeedPin(t *testing.T) {
	db := newDB()
	addr, stop, _ := startServerClock(t, db)
	defer stop()
	c := dial(t, addr)
	defer c.Close()
	send(t, c, protocol.MsgAccountLogin, loginBody("tester", "secret", protocol.AppVersion))
	if ty, _ := read(t, c); ty != protocol.MsgCNFAccountLogin {
		t.Fatalf("login got %#x", ty)
	}

	var create protocol.MsgCreateCharacterBody
	create.Slot = 1
	copy(create.MobName[:], "NewHero")
	send(t, c, protocol.MsgCreateCharacter, create.Encode())
	if ty, _ := read(t, c); ty != protocol.MsgNewCharacterFail {
		t.Errorf("create without PIN got %#x, want NewCharacterFail", ty)
	}

	var del protocol.MsgDeleteCharacterBody
	copy(del.Password[:], "secret")
	send(t, c, protocol.MsgDeleteCharacter, del.Encode())
	if ty, _ := read(t, c); ty != protocol.MsgDeleteCharacterFail {
		t.Errorf("delete without PIN got %#x, want DeleteCharacterFail", ty)
	}

	send(t, c, protocol.MsgCharacterLogin, (&protocol.MsgCharacterLoginBody{}).Encode())
	if ty, _, ok := readMaybe(t, c); ok && ty == protocol.MsgCNFCharacterLogin {
		t.Error("entered the world without the PIN")
	}

	secureFrame(t, c, "9999", 1)
	if ty, _, ok := readMaybe(t, c); ok && ty == protocol.MsgAccountSecure {
		t.Error("PIN changed without being validated first")
	}
	if db.created != 0 || db.deleted != 0 {
		t.Errorf("backend called: created=%d deleted=%d", db.created, db.deleted)
	}
}

// Every guild's fame is zeroed on Sunday at 00:00 (DBSrv/Server.cpp:2061-2083).
func TestGuildFameWeeklyReset(t *testing.T) {
	w := world.New(world.Config{GridDim: 16}, slog.New(slog.DiscardHandler), nil, nil)
	d := New(Config{})
	w.SetGuildFame(7, 1300)

	now := time.Date(2026, 12, 25, 23, 59, 59, 0, time.Local) // Friday
	d.now = func() time.Time { return now }
	d.resetGuildFameWeekly(w)
	now = now.Add(time.Second) // Saturday
	d.resetGuildFameWeekly(w)
	if gi, _ := w.GuildInfo(7); gi.Fame != 1300 {
		t.Fatalf("fame = %d before Sunday, want 1300", gi.Fame)
	}
	now = time.Date(2026, 12, 27, 0, 0, 1, 0, time.Local) // Sunday
	d.resetGuildFameWeekly(w)
	if gi, _ := w.GuildInfo(7); gi.Fame != 0 {
		t.Errorf("fame = %d on Sunday, want 0", gi.Fame)
	}
	w.SetGuildFame(7, 50)
	now = now.Add(time.Hour)
	d.resetGuildFameWeekly(w)
	if gi, _ := w.GuildInfo(7); gi.Fame != 50 {
		t.Errorf("fame = %d, reset ran twice in the same Sunday", gi.Fame)
	}
}

// The wrong-password lockout is cleared every 10 minutes
// (TMSrv/ProcessSecMinTimer.cpp:2645-2646); without it three typos, or a
// stranger's, keep the account locked until a restart.
func TestFailedLoginsClearEveryTenMinutes(t *testing.T) {
	d := New(Config{})
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	d.now = func() time.Time { return now }
	d.clearFailedLogins()
	d.fails["victim"] = 3

	now = now.Add(9 * time.Minute)
	d.clearFailedLogins()
	if d.fails["victim"] != 3 {
		t.Fatalf("fails = %d after 9 min, want 3", d.fails["victim"])
	}
	now = now.Add(time.Minute)
	d.clearFailedLogins()
	if d.fails["victim"] != 0 {
		t.Errorf("fails = %d after 10 min, want 0", d.fails["victim"])
	}
}

// /gm ban <name> <days> blocks until a date; an invalid duration applies nothing.
func TestGMBanDays(t *testing.T) {
	db := gmDB()
	addr, stop, _ := startServerClock(t, db)
	defer stop()
	mod := enterWorldAs(t, addr, "mod")
	defer mod.Close()

	gmFrame(t, mod, "ban someone 7")
	if _, ok := db.blockedState(t, "someone"); !ok || db.blockDays("someone") != 7 {
		t.Errorf("ban days = %d, want 7", db.blockDays("someone"))
	}
	gmFrame(t, mod, "ban other 7d") // a typo must not become a permanent ban
	expectStillConnected(t, mod)
	db.mu.Lock()
	_, banned := db.blockedNames["other"]
	db.mu.Unlock()
	if banned {
		t.Error("ban with an invalid duration was applied")
	}
}
