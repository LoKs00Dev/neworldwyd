package world

import (
	"context"
	"time"
)

// autoSaveTimeout bounds a periodic save: later writes of the account queue
// behind it (SaveTurn), so a hung dbServer call must end.
const autoSaveTimeout = 10 * time.Second

// SaveTurn reserves the account's next database write, in loop order. The
// returned func runs write after every earlier reservation has finished, so an
// older snapshot never lands over a newer one. It must be called exactly once,
// off the loop (or inline during shutdown). Loop-only.
func (w *World) SaveTurn(accountID int64) func(write func()) {
	if w.saveTail == nil {
		w.saveTail = make(map[int64]chan struct{})
	}
	prev, next := w.saveTail[accountID], make(chan struct{})
	w.saveTail[accountID] = next
	return func(write func()) {
		defer close(next)
		if prev != nil {
			<-prev
		}
		write()
	}
}

// accountWriting reports whether a reserved write of the account is unfinished.
func (w *World) accountWriting(accountID int64) bool {
	tail := w.saveTail[accountID]
	if tail == nil {
		return false
	}
	select {
	case <-tail:
		return false
	default:
		return true
	}
}

// SaveNextPlayer is the legacy rotating autosave (ProcessSecTimer, SaveUser):
// it persists the next in-play character after the previous pick, with the
// account cargo in the same transaction so a crash cannot split a deposit or
// withdrawal. An account with a write pending is passed over: its live state may
// be behind what is being committed. Loop-only.
// Legacy: SaveCount pass of ProcessSecTimer (ProcessSecMinTimer.cpp:169-197).
func (w *World) SaveNextPlayer() {
	for range len(w.sessions) {
		w.saveCursor = (w.saveCursor + 1) % len(w.sessions)
		s := w.sessions[w.saveCursor]
		if s == nil || s.closed || s.Mode != UserPlay || s.AccountID == 0 ||
			w.entities[s.Conn] == nil || w.accountWriting(s.AccountID) {
			continue
		}
		cs := w.characterSave(s)
		if w.cargo[s.AccountID] != nil {
			cargo := w.cargoSave(s.AccountID)
			cs.Cargo = &cargo
		}
		turn, p := w.SaveTurn(s.AccountID), w.persist
		w.saveWG.Add(1)
		go func() {
			defer w.saveWG.Done()
			turn(func() {
				ctx, cancel := context.WithTimeout(context.Background(), autoSaveTimeout)
				defer cancel()
				if err := p.SaveOnShutdown(ctx, cs); err != nil {
					w.log.Warn("autosave failed", "account", cs.AccountID, "slot", cs.Slot, "err", err)
				}
			})
		}()
		return
	}
}
