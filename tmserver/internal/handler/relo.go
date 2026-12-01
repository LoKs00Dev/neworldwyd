package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// /relo refusals and notice (Release/TMsrv/run/Language.txt, cp1252).
const (
	msgCantUseKilled         = "N\xe3o pode usar quando morto."                                          // _NN_Cant_Use_Killed (90)
	msgOnlyToPartyOrGuild    = "N\xe3o pode usar em membros da guilda ou grupo."                         // _NN_Only_To_Party_Or_Guild (94)
	msgDidntLearnSummonSkill = "S\xf3 pode usar quando convocado pelo grupo ou pelo L\xedder da Guilda." // _NN_Didnt_Learn_Summon_Skill (95)
	msgTooHighLevel          = "N\xe3o pode transferir ou convocar devido a n\xedvel alto."              // _NN_Too_High_Level (97)
	msgRelocateToYou         = "[%s] teletransportou at\xe9 sua posi\xe7\xe3o."                          // _SN_S_Relocate_To_You (100)
	reloSummonSkill          = 0x40000                                                                   // FM LearnedSkill bit that enables /relo
)

// reloMedal reports the Equip[12] medals that enable /relo (+30 levels).
func reloMedal(idx int16) bool {
	return idx == 522 || idx == 509 || idx >= 529 && idx <= 531 || idx >= 535 && idx <= 537
}

// relocate is /relo <name> (_MSG_MessageWhisper.cpp, region _NN_Relocate): the
// caller teleports to a party member. Admin = GM bus moderator (not Level >= 1000).
func (d *Dispatcher) relocate(w *world.World, s *world.Session, name string) {
	e := w.Entity(s.Conn)
	if e == nil {
		return
	}
	admin := s.AccessLevel >= world.AccessModerator
	if e.HP <= 0 {
		d.sendClientMessage(w, s, msgCantUseKilled)
		return
	}
	if name == "" {
		return
	}
	if len(name) > 14 { // legacy zeroes String[NAME_LENGTH-2..]
		name = name[:14]
	}
	ts, te := w.SessionByName(name)
	if ts == nil || te == nil || ts.Mode != world.UserPlay {
		d.notify(w, s, NoticeNotConnected)
		return
	}
	myLeader, targetLeader := e.Leader, te.Leader
	if myLeader <= 0 {
		myLeader = s.Conn
	}
	if targetLeader <= 0 {
		targetLeader = ts.Conn
	}
	// Parity: myLeader is never 0 after the fallback, so the legacy guild terms
	// are dead and only a shared party passes.
	if myLeader != targetLeader && !admin {
		d.sendClientMessage(w, s, msgOnlyToPartyOrGuild)
		return
	}
	mode := 0
	if reloMedal(e.Equip[12].Index) {
		mode = 1
	}
	if e.Class == 1 && e.LearnedSkill&reloSummonSkill != 0 {
		mode = 2
	}
	if mode == 0 && !admin {
		d.sendClientMessage(w, s, msgDidntLearnSummonSkill)
		return
	}
	if d.attrs != nil && te.X >= 0 && te.Y >= 0 && d.attrs.At(int(te.X)/4, int(te.Y)/4)&attrNoSummon != 0 && !admin {
		d.notify(w, s, NoticeCantUseHere)
		return
	}
	dif := e.Level
	switch mode {
	case 1:
		dif += 30
	case 2:
		dif += int32(e.Special[3]) + 30
	}
	if te.Level > dif && !admin {
		d.sendClientMessage(w, s, msgTooHighLevel)
		return
	}
	x, y := te.X, te.Y
	d.doTeleport(w, s, x, y)
	d.log.Info("relo", "account", s.AccountName, "target", te.Name, "x", x, "y", y)
	if !admin {
		d.sendClientMessage(w, ts, fmt.Sprintf(msgRelocateToYou, e.Name))
	}
}
