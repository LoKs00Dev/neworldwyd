package world

import (
	"fmt"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
)

// Maintenance countdown texts (cp1252, like Language.txt). The legacy reboot
// countdown (ProcessSecMinTimer.cpp:105, Language.txt 17-22) speaks of a
// restart; these name the maintenance shutdown instead.
const (
	maintenanceCountdownText = "AVISO: Servidor ser\xe1 desligado para manuten\xe7\xe3o em %d segundos."
	maintenanceNowText       = "AVISO: Desligando para manuten\xe7\xe3o..."
)

// maintenanceMarks are the seconds-left marks that get a notice.
var maintenanceMarks = []int{30, 20, 10, 5, 4, 3, 2, 1}

// MaintenanceCountdown warns in-play players that the server is shutting down
// and returns when the countdown ends; the caller then cancels Serve. The loop
// keeps running meanwhile, so the game stays playable. It returns at once when
// nobody is in play or the loop has already stopped. Safe from any goroutine.
func (w *World) MaintenanceCountdown(total time.Duration) {
	playing := 0
	if !w.inLoop(func(w *World) {
		w.ForEachPlaying(-1, func(*Session, *Entity) { playing++ })
	}) || playing == 0 {
		return
	}
	w.log.Info("maintenance countdown", "players", playing, "total", total)
	start := time.Now()
	secs := int(total / time.Second)
	for _, mark := range maintenanceMarks {
		if mark > secs {
			continue
		}
		time.Sleep(time.Until(start.Add(time.Duration(secs-mark) * time.Second)))
		if !w.inLoop(func(w *World) { w.noticeAll(fmt.Sprintf(maintenanceCountdownText, mark)) }) {
			return
		}
	}
	time.Sleep(time.Until(start.Add(total)))
	w.inLoop(func(w *World) { w.noticeAll(maintenanceNowText) })
}

// noticeAll is the legacy SendNotice: a MessagePanel with HEADER.ID 0 (the
// only ID the client shows) to every in-play session. Loop-only.
func (w *World) noticeAll(text string) {
	body := protocol.EncodeMessagePanelBody(text)
	w.ForEachPlaying(-1, func(s *Session, _ *Entity) {
		w.SendTo(s, protocol.Header{Type: protocol.MsgMessagePanel}, body)
	})
}

// inLoop runs fn on the loop goroutine and waits for it. It reports false if
// the loop stopped before fn ran.
func (w *World) inLoop(fn func(*World)) bool {
	ran := make(chan struct{})
	w.GoDetached(func() func(*World) {
		return func(w *World) {
			fn(w)
			close(ran)
		}
	})
	select {
	case <-ran:
		return true
	case <-w.done:
		return false
	}
}
