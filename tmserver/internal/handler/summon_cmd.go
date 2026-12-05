package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// /summon refusals and the /online reply (Release/TMsrv/run/Language.txt, cp1252).
const (
	msgCantUseYourself = "N\xe3o pode usar em si mesmo."           // _NN_Cant_Use_To_Yourself (92)
	msgCantUseOnKilled = "N\xe3o pode usar em personagens mortos." // _NN_Cant_Use_To_Killed (93)
	msgOnline          = "Somos %d jogadore(s) online."
)

// summonPlayer is /summon <name> (_MSG_MessageWhisper.cpp:934-1040): a Foema
// with the summon skill pulls a party member next to itself.
func (d *Dispatcher) summonPlayer(w *world.World, s *world.Session, name string) {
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
	if len(name) > 14 {
		name = name[:14]
	}
	ts, te := w.SessionByName(name)
	if ts == nil || te == nil || ts.Mode != world.UserPlay {
		d.notify(w, s, NoticeNotConnected)
		return
	}
	if ts.Conn == s.Conn {
		d.sendClientMessage(w, s, msgCantUseYourself)
		return
	}
	if te.HP <= 0 && !admin {
		d.sendClientMessage(w, s, msgCantUseOnKilled)
		return
	}
	myLeader, targetLeader := e.Leader, te.Leader
	if myLeader <= 0 {
		myLeader = s.Conn
	}
	if targetLeader <= 0 {
		targetLeader = ts.Conn
	}
	// As in relocate, the legacy guild terms are dead: only a shared party passes.
	if myLeader != targetLeader && !admin {
		d.sendClientMessage(w, s, msgOnlyToPartyOrGuild)
		return
	}
	if (e.Class != 1 || e.LearnedSkill&reloSummonSkill == 0) && !admin {
		d.sendClientMessage(w, s, msgDidntLearnSummonSkill)
		return
	}
	if d.attrs != nil && d.attrs.At(int(e.X)/4, int(e.Y)/4)&attrNoSummon != 0 && !admin {
		d.notify(w, s, NoticeCantUseHere)
		return
	}
	if te.Level > e.Level+int32(e.Special[3])+30 && !admin {
		d.sendClientMessage(w, s, msgTooHighLevel)
		return
	}
	if te.X&^0xFF == 0 && te.Y&^0xFF == 0 {
		d.notify(w, s, NoticeCantUseHere) // target in the unused map corner
		return
	}
	x, y, ok := d.freeCellAtOrNear(w, e.X, e.Y)
	if !ok {
		return
	}
	d.doTeleport(w, ts, x, y)
	d.sendClientMessage(w, ts, fmt.Sprintf(msgSummonedBy, e.Name))
	d.log.Info("summon", "account", s.AccountName, "target", te.Name, "x", x, "y", y)
}

// showOnline is /online (_MSG_MessageWhisper.cpp:611).
func (d *Dispatcher) showOnline(w *world.World, s *world.Session) {
	n := 0
	w.ForEachPlaying(-1, func(*world.Session, *world.Entity) { n++ })
	d.sendClientMessage(w, s, fmt.Sprintf(msgOnline, n))
}
