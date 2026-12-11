package handler

import (
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestCrackLimitReturnsToSelection: at CrackErrorLimit in play the legacy shows
// _NN_Bad_Network_Packets and runs CharLogOut (Server.cpp:1008-1012); the
// connection stays open. Errors past the limit while the save is pending must
// not start a second logout.
func TestCrackLimitReturnsToSelection(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, tradeDB())
	c := enterWorldAs(t, addr, "tester")
	defer c.Close()
	var s *world.Session
	runInLoop(t, w, func() {
		w.SetCrackLimitHandler(d.CrackLimit)
		s, _ = w.SessionByName("Hero")
		if s == nil {
			return
		}
		for range world.CrackErrorLimit + 5 {
			w.AddCrackError(s, 0, 0)
		}
	})
	if s == nil {
		t.Fatal("player not in world")
	}

	if got := readPanelText(t, c); got != nnBadNetworkPackets {
		t.Fatalf("panel = %q, want %q", got, nnBadNetworkPackets)
	}
	readUntil(t, c, protocol.MsgCNFCharacterLogout)
	for {
		ty, _, ok := readMaybe(t, c)
		if !ok {
			break
		}
		if ty == protocol.MsgCNFCharacterLogout {
			t.Fatal("second CNFCharacterLogout: logout ran twice")
		}
	}
	var mode world.Mode
	runInLoop(t, w, func() { mode = s.Mode })
	if mode != world.UserSelChar {
		t.Fatalf("mode = %v, want UserSelChar", mode)
	}
}

// TestClientUpdateScoreIsCrack: a client-sent _MSG_UpdateScore counts one crack
// error (ProcessClientMessage.cpp:106-110).
func TestClientUpdateScoreIsCrack(t *testing.T) {
	addr, _, w, _ := startKefraServer(t, tradeDB())
	c := enterWorldAs(t, addr, "tester")
	defer c.Close()
	send(t, c, protocol.MsgUpdateScore, make([]byte, 8))
	var got int
	for range 20 {
		runInLoop(t, w, func() {
			if s, _ := w.SessionByName("Hero"); s != nil {
				got = s.CrackError
			}
		})
		if got == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("CrackError = %d, want 1", got)
}

// TestCharacterLoginClearsCrackError: entering the world zeroes NumError
// (ProcessDBMessage.cpp:859), so errors from a previous character do not count
// toward CrackErrorLimit after a return to character selection.
func TestCharacterLoginClearsCrackError(t *testing.T) {
	addr, _, w, _ := startKefraServer(t, tradeDB())
	c := enterWorldAs(t, addr, "tester")
	defer c.Close()
	var s *world.Session
	runInLoop(t, w, func() {
		s, _ = w.SessionByName("Hero")
		if s != nil {
			s.CrackError = 7
		}
	})
	if s == nil {
		t.Fatal("player not in world")
	}

	send(t, c, protocol.MsgCharacterLogout, nil)
	readUntil(t, c, protocol.MsgCNFCharacterLogout)
	var body protocol.MsgCharacterLoginBody
	send(t, c, protocol.MsgCharacterLogin, body.Encode())
	readUntil(t, c, protocol.MsgCNFCharacterLogin)

	var got int
	runInLoop(t, w, func() { got = s.CrackError })
	if got != 0 {
		t.Fatalf("CrackError after re-entering = %d, want 0", got)
	}
}
