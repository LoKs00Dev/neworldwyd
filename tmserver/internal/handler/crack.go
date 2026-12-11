package handler

import "github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"

const nnBadNetworkPackets = "Rede est\xe1 inst\xe1vel. Saindo do jogo." // _NN_Bad_Network_Packets (23)

// CrackLimit is the world's CrackErrorLimit hook. The legacy answers the limit
// with a panel and CharLogOut, a return to character selection, not a
// disconnect (Server.cpp:1008-1012). Outside play the server owner's choice is
// kept: a flood at login or selection still drops the connection. A session
// waiting on the DB is left to finish that flow.
func (d *Dispatcher) CrackLimit(w *world.World, s *world.Session) {
	switch s.Mode {
	case world.UserPlay:
		// Past the limit the logout from reaching it is still saving (Mode stays
		// UserPlay until then); re-login zeroes the count, so >limit in play means pending.
		if s.CrackError > world.CrackErrorLimit {
			return
		}
		d.sendClientMessage(w, s, nnBadNetworkPackets)
		d.returnToCharacterSelection(w, s, nil)
	case world.UserWaitDB:
	default:
		w.Close(s)
	}
}
