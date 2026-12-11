package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
)

// TestReplyWithNoOneToAnswer: /r before any whisper says so
// (_MSG_MessageWhisper.cpp:1582-1585), not "not connected".
func TestReplyWithNoOneToAnswer(t *testing.T) {
	addr, stop, _ := startServerClock(t, chatDB())
	defer stop()
	a := enterWorldAs(t, addr, "tester")
	defer a.Close()
	whisperFrame(t, a, whisperReply, "oi")
	expectPanel(t, a, msgNoOneToReply)
}

// TestWaterZoneTileNeedsScroll: the Zona Elemental entrance tile refuses a
// walk-in teleport with the legacy text (_MSG_ReqTeleport.cpp:26-30).
func TestWaterZoneTileNeedsScroll(t *testing.T) {
	addr, _, w, _ := startKefraServer(t, tradeDB())
	c := enterWorldAs(t, addr, "tester")
	defer c.Close()
	runInLoop(t, w, func() {
		s, _ := w.SessionByName("Hero")
		w.SetEntityPos(s.Conn, 1965, 1773)
	})
	send(t, c, protocol.MsgReqTeleport, nil)
	expectPanel(t, c, msgOnlyByWaterScroll)
}
