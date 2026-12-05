package world

import (
	"context"
	"sync"
	"testing"
	"time"
)

// saveLog records character saves; gate, when set, holds SaveOnShutdown.
type saveLog struct {
	NopPersistence
	mu    sync.Mutex
	saves []CharacterSave
	gate  chan struct{}
}

func (l *saveLog) SaveOnShutdown(_ context.Context, s CharacterSave) error {
	if l.gate != nil {
		<-l.gate
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.saves = append(l.saves, s)
	return nil
}

func autosaveWorld(p Persistence, accounts ...int64) *World {
	w := New(Config{GridDim: 16}, slogDiscard(), p, nil)
	for i, acc := range accounts {
		conn := i + 1
		w.sessions[conn] = &Session{Conn: conn, AccountID: acc, Mode: UserPlay}
		w.entities[conn] = &Entity{ID: conn, Coin: int32(acc)}
	}
	return w
}

func TestSaveNextPlayerRotatesWithCargo(t *testing.T) {
	l := &saveLog{}
	w := autosaveWorld(l, 10, 20)
	w.sessions[3] = &Session{Conn: 3, AccountID: 30, Mode: UserWaitDB}
	w.SetCargo(10, &CargoState{Coin: 77})
	for range 3 {
		w.SaveNextPlayer()
		w.saveWG.Wait()
	}
	var got []int64
	for _, s := range l.saves {
		got = append(got, s.AccountID)
	}
	if len(got) != 3 || got[0] != 10 || got[1] != 20 || got[2] != 10 {
		t.Fatalf("saved accounts = %v, want [10 20 10]", got)
	}
	if c := l.saves[0].Cargo; c == nil || c.Coin != 77 || c.AccountID != 10 {
		t.Fatalf("cargo travelling with the character = %+v", c)
	}
	if l.saves[1].Cargo != nil {
		t.Fatalf("unloaded cargo must not be written: %+v", l.saves[1].Cargo)
	}
}

func TestSaveNextPlayerSkipsAccountBeingWritten(t *testing.T) {
	l := &saveLog{}
	w := autosaveWorld(l, 10)
	turn := w.SaveTurn(10)
	w.SaveNextPlayer()
	turn(func() {})
	w.saveWG.Wait()
	if len(l.saves) != 0 {
		t.Fatalf("saved while another write was pending: %d", len(l.saves))
	}
	w.SaveNextPlayer()
	w.saveWG.Wait()
	if len(l.saves) != 1 {
		t.Fatalf("saves after the write finished = %d, want 1", len(l.saves))
	}
}

func TestLaterSaveWaitsForEarlierOne(t *testing.T) {
	l := &saveLog{gate: make(chan struct{})}
	w := autosaveWorld(l, 10)
	w.SaveNextPlayer() // older snapshot, held by the gate
	w.entities[1].Coin = 999
	w.SaveCharacterAsync(w.sessions[1])
	time.Sleep(20 * time.Millisecond)
	l.gate <- struct{}{}
	l.gate <- struct{}{}
	w.saveWG.Wait()
	if len(l.saves) != 2 || l.saves[1].Coin != 999 {
		t.Fatalf("newest save must land last: %+v", l.saves)
	}
}
