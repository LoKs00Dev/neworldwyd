package world

import (
	"log/slog"
	"net"
	"testing"
)

// Connections that never log in cannot fill the player slots: past the cap the
// oldest one is closed, and logged-in players are never touched.
func TestOldestPendingConnectionIsEvicted(t *testing.T) {
	w := New(Config{GridDim: 16, MaxPendingLogins: 2}, slog.New(slog.DiscardHandler), nil, nil)
	connect := func() *Session {
		server, client := net.Pipe()
		t.Cleanup(func() { _ = client.Close(); _ = server.Close() })
		before := map[*Session]bool{}
		for _, s := range w.sessions {
			before[s] = true
		}
		connectEvent{conn: server, ip: "x"}.apply(w)
		for _, s := range w.sessions {
			if s != nil && !before[s] {
				return s
			}
		}
		t.Fatal("connection not accepted")
		return nil
	}

	player := connect()
	player.AccountID, player.Mode = 7, UserSelChar
	first, second := connect(), connect()
	third := connect()

	if w.sessions[first.Conn] == first {
		t.Error("oldest pending connection still open")
	}
	for name, s := range map[string]*Session{"player": player, "second": second, "third": third} {
		if w.sessions[s.Conn] != s {
			t.Errorf("%s connection was closed", name)
		}
	}
}
