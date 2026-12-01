package world

import "runtime/debug"

// The loop owns every session, so one panicking handler would otherwise take the
// whole server down (every player drops and loses progress since the last save).
// The legacy server had no such guard; this is a deliberate stability deviation.

// applyGuarded applies one loop event, containing a panic to that event: it is
// logged with its stack and the session that triggered it is disconnected.
//
// shortcut: state the handler had already mutated is not rolled back; a "panic in
// world event" log is a bug to fix, not a condition to rely on.
func (w *World) applyGuarded(ev event) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		var offender *Session
		kind := "event"
		switch e := ev.(type) {
		case frameEvent:
			offender, kind = e.s, "frame "+formatSendType(e.header.Type)
		case callbackEvent:
			offender, kind = e.sess, "callback"
		case tickEvent:
			kind = "tick"
		}
		w.log.Error("panic in world event", "kind", kind, "panic", r, "stack", string(debug.Stack()))
		if offender != nil && w.sessions[offender.Conn] == offender {
			w.kickGuarded(offender)
		}
	}()
	ev.apply(w)
}

// kickGuarded disconnects a session, containing a panic from its teardown.
func (w *World) kickGuarded(s *Session) {
	defer func() {
		if r := recover(); r != nil {
			w.log.Error("panic while disconnecting session", "conn", s.Conn, "panic", r, "stack", string(debug.Stack()))
		}
	}()
	w.Kick(s)
}

// logPanic reports a panic recovered on an off-loop goroutine.
func (w *World) logPanic(where string, recovered any) {
	w.log.Error("panic off the world loop", "where", where, "panic", recovered, "stack", string(debug.Stack()))
}
