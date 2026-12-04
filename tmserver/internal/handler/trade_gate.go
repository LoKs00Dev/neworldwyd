package handler

import "github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"

const (
	nnCantTradePKMode = "A troca n\xe3o fica dispon\xedvel com o modo PK ativado." // _NN_Cant_trade_pkmode (331)
	nnDenyWhisper     = "N\xe3o \xe9 poss\xedvel sussurrar para este jogador."     // _NN_Deny_Whisper (165)
)

// tradeModeRefusal is the PK-mode and whisper-block gate of _MSG_Trade, in the
// legacy order. Empty means the two sessions may trade.
func tradeModeRefusal(me, other *world.Session, e, oe *world.Entity) string {
	switch {
	case e.PKMode || oe.PKMode:
		return nnCantTradePKMode
	case me.Whisper || other.Whisper:
		return nnDenyWhisper
	}
	return ""
}
