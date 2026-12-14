package handler

import (
	"log/slog"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestGuildHiddenLeavesCreateMobAndScore: with the medal hidden (/guildoff) the
// clients must see Guild 0, or the client refuses to attack a guildmate in a PvP
// zone (GetFunc.cpp:1116, SendFunc.cpp:1281).
func TestGuildHiddenLeavesCreateMobAndScore(t *testing.T) {
	d := New(Config{Log: slog.New(slog.DiscardHandler)})
	e := &world.Entity{ID: 1, Guild: 7, GuildLevel: 9, HP: 100}
	if got := d.createMobFrom(e, 0); got.Guild != 7 || got.GuildMemberType != 9 {
		t.Fatalf("visible guild = %d/%d, want 7/9", got.Guild, got.GuildMemberType)
	}
	e.GuildHidden = true
	if got := d.createMobFrom(e, 0); got.Guild != 0 || got.GuildMemberType != 0 {
		t.Errorf("hidden CreateMob guild = %d/%d, want 0/0", got.Guild, got.GuildMemberType)
	}
	if sc := d.computeScore(e); sc.Guild != 0 {
		t.Errorf("hidden score guild = %d, want 0", sc.Guild)
	}
}

func TestSetGuildDisableSignalsAndFlags(t *testing.T) {
	d := New(Config{Log: slog.New(slog.DiscardHandler)})
	w := world.New(world.Config{GridDim: 16}, slog.New(slog.DiscardHandler), nil, nil)
	s := &world.Session{Conn: 1, Mode: world.UserPlay}
	e := &world.Entity{ID: 1, Guild: 7, HP: 100}
	d.setGuildDisable(w, s, e, true)
	if !s.GuildDisable || !e.GuildHidden {
		t.Fatalf("flags = %v/%v, want true/true", s.GuildDisable, e.GuildHidden)
	}
	if n := w.SentOfType(s, protocol.MsgGuildDisable); n != 1 {
		t.Errorf("GuildDisable signals = %d, want 1", n)
	}
	d.setGuildDisable(w, s, e, true) // no change: silent
	if n := w.SentOfType(s, protocol.MsgGuildDisable); n != 1 {
		t.Errorf("repeat /guildoff re-sent the signal (%d)", n)
	}
	d.setGuildDisable(w, s, e, false)
	if s.GuildDisable || e.GuildHidden {
		t.Error("/guildon did not clear the flags")
	}
}
