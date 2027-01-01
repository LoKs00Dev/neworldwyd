package handler

import "testing"

// /getout drops citizenship (_MSG_MessageWhisper.cpp:57-65).
func TestGetOut(t *testing.T) {
	db := newDB()
	st := baseMortalState(4)
	st.Citizen = 1
	db.loadResult = st
	addr, stop := startServerShop(t, db, nil)
	defer stop()
	c := enterWorld(t, addr)
	defer c.Close()

	whisperFrame(t, c, "getout", "")
	expectPanel(t, c, msgNoCitizenship)
}
