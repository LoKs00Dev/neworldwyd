package handler

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Guild fame must reach the dbServer, and the newest value must be the last one
// written even when it changes while an earlier save is still in flight.
func TestGuildFamePersisted(t *testing.T) {
	db := &fakeDB{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := New(Config{Log: log})
	w := world.New(world.Config{GridDim: 16}, log, db, d.Handle)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = w.Serve(ctx, ln) }()
	defer func() { cancel(); <-done }()

	runInLoop(t, w, func() {
		d.setGuildFame(w, 7, 150)
		d.setGuildFame(w, 7, 250)
		d.setGuildFame(w, 0, 99) // no guild: nothing to write
	})
	deadline := time.Now().Add(2 * time.Second)
	for {
		db.mu.Lock()
		saves := append([][2]int(nil), db.guildFameSaves...)
		db.mu.Unlock()
		if len(saves) == 2 && saves[0] == [2]int{7, 150} && saves[1] == [2]int{7, 250} {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("fame saves = %v, want [[7 150] [7 250]]", saves)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
