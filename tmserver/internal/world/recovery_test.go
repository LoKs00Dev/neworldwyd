package world

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
)

// A panic inside an event must not escape the loop.
func TestApplyGuardedContainsPanic(t *testing.T) {
	w := New(Config{GridDim: 16}, slog.New(slog.DiscardHandler), nil, nil)
	ran := false
	w.applyGuarded(worldCallbackEvent{cb: func(*World) { ran = true; panic("boom") }})
	if !ran {
		t.Fatal("callback did not run")
	}
	// The loop keeps applying events afterwards.
	ok := false
	w.applyGuarded(worldCallbackEvent{cb: func(*World) { ok = true }})
	if !ok {
		t.Fatal("next event not applied")
	}
}

// Work that panics off the loop must not crash the process.
func TestGoDetachedContainsPanic(t *testing.T) {
	w := New(Config{GridDim: 16}, slog.New(slog.DiscardHandler), nil, nil)
	done := make(chan struct{})
	w.GoDetached(func() func(*World) {
		defer close(done)
		panic("boom")
	})
	<-done
}

// A handler panic drops only the offending connection; others keep being served.
func TestHandlerPanicDropsOnlyOffender(t *testing.T) {
	const boom, echo = protocol.Type(0x0101), protocol.Type(0x0102)
	addr, stop := testWorld(t, func(w *World, s *Session, h protocol.Header, _ []byte) {
		if h.Type == boom {
			panic("boom")
		}
		w.SendTo(s, protocol.Header{Type: h.Type}, nil)
	}, nil)
	defer stop()
	bad, good := dialClient(t, addr), dialClient(t, addr)
	defer func() { _ = bad.Close(); _ = good.Close() }()

	sendFrame(t, bad, protocol.Header{Type: boom}, nil)
	_ = bad.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.Copy(io.Discard, bad); err != nil {
		t.Fatalf("offender not closed cleanly: %v", err)
	}
	sendFrame(t, good, protocol.Header{Type: echo}, nil)
	if h, _ := readFrame(t, good); h.Type != echo {
		t.Fatalf("reply type = %#x, want %#x", h.Type, echo)
	}
}
