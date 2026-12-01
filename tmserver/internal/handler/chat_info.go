package handler

import (
	"context"
	"fmt"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Informational chat commands of _MSG_MessageWhisper.cpp. Texts are the
// Language.txt entries in their Windows-1252 bytes.
const (
	dnNoTownspeople = "Voc\xea n\xe3o possui cidadania." // _DN_NO_TOWNSPEOPLE (513)
	nnNoHaveQuest   = "N\xe3o h\xe1 quest em progresso." // _NN_NoHave_Quest (384)
	dnPlayQuestFmt  = "Voc\xea concluiu a Quest %s."     // _DN_Play_Quest (383)
)

// qstContracts are the Arch crystal-quest stage names (QuestInfo.Arch.Cristal
// 1..4) of /qst (:165-183).
var qstContracts = [...]string{1: "Contrato de Elime", 2: "Contrato de Sylphed", 3: "Contrato de Thelion", 4: "Contrato de Noas"}

// getout is /getout (:57-65): drop the city citizenship.
func (d *Dispatcher) getout(w *world.World, s *world.Session) {
	e := w.Entity(s.Conn)
	if e == nil {
		return
	}
	e.Citizen = 0
	d.sendClientMessage(w, s, dnNoTownspeople)
	d.log.Info("getout", "conn", s.Conn, "name", e.Name)
}

// questInfo is /qst: the Arch crystal-quest stage. A stage past 4 sends the
// previous text buffer in the legacy (stale temp); here it sends nothing.
func (d *Dispatcher) questInfo(w *world.World, s *world.Session) {
	e := w.Entity(s.Conn)
	if e == nil {
		return
	}
	switch st := int(e.ArchCrystalStage); {
	case st == 0:
		d.sendClientMessage(w, s, nnNoHaveQuest)
	case st < len(qstContracts):
		d.sendClientMessage(w, s, fmt.Sprintf(dnPlayQuestFmt, qstContracts[st]))
	}
}

// serverTime is /time (:1057-1070): the server's local date and time.
func (d *Dispatcher) serverTime(w *world.World, s *world.Session) {
	d.sendClientMessage(w, s, d.now().In(time.Local).Format("02-01-2006 15:04:05"))
}

// donateBalanceFmt is the /donate reply (_MSG_MessageWhisper.cpp:1391-1396).
const donateBalanceFmt = "Voc\xea possui %d de donate."

// showDonate is /donate: the account's donate wallet. The legacy read the
// in-memory pUser.Donate; the wallet now lives in account.donate_balance (web
// shop, Cosmo Energia), so it is read off the loop.
func (d *Dispatcher) showDonate(w *world.World, s *world.Session) {
	if s.AccountID == 0 {
		return
	}
	accID := s.AccountID
	p := w.Persistence()
	w.Go(s, func() func(*world.World, *world.Session) {
		bal, err := p.DonateBalance(context.Background(), accID)
		return func(w *world.World, s *world.Session) {
			if err != nil {
				d.log.Warn("donate balance failed", "conn", s.Conn, "err", err)
				d.notify(w, s, NoticeDBError)
				return
			}
			d.sendClientMessage(w, s, fmt.Sprintf(donateBalanceFmt, bal))
		}
	})
}
