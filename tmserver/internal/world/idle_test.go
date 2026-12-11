package world

import (
	"log/slog"
	"net"
	"testing"
	"time"
)

// CheckIdle (Server.cpp:4759): a connection that sends nothing is closed.
func TestReadLoopDropsIdleConnection(t *testing.T) {
	w := New(Config{GridDim: 16, IdleTimeout: 20 * time.Millisecond}, slog.Default(), nil, nil)
	server, client := net.Pipe()
	defer func() { _ = client.Close() }()
	defer func() { _ = server.Close() }()
	go w.readLoop(&Session{conn: server})
	select {
	case ev := <-w.events:
		if _, ok := ev.(disconnectEvent); !ok {
			t.Fatalf("event = %T, want disconnectEvent", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("idle connection was not dropped")
	}
}
