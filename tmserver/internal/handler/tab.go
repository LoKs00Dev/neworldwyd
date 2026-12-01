package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// /tab (_MSG_MessageWhisper.cpp:539-588): sets the title shown under the nick
// (pMob.Tab, CreateMob.Tab[26]) and re-broadcasts the player. Mortals below
// stored level 69 are refused with _DN_Level_Limit(70).
const (
	tabMinLevel    = 69
	tabLimitLevel  = 70
	tabMaxLen      = 25                                            // Tab[26] keeps its NUL
	dnLevelLimitFm = "Somente acima do n\xedvel %d pode utilizar." // _DN_Level_Limit (373)
)

func (d *Dispatcher) setTab(w *world.World, s *world.Session, text string) {
	e := w.Entity(s.Conn)
	if e == nil || e.Mode != world.MobUser {
		return
	}
	if e.Level < tabMinLevel && e.ClassMaster == classMasterMortal {
		d.sendClientMessage(w, s, fmt.Sprintf(dnLevelLimitFm, tabLimitLevel))
		return
	}
	if len(text) > tabMaxLen {
		text = text[:tabMaxLen]
	}
	e.Tab = text
	if s.AutoTrade != nil {
		d.sendShopPose(w, s, e) // GetCreateMobTrade path (TradeMode != 0)
		return
	}
	d.broadcastPKState(w, s, e) // CreateMob + PKInfo to self and view
}
