package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/combine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// RateSet is one consistent snapshot of the Common/Settings rate tables and
// everything derived from them (the combine catalog copies CompRate's Anct
// chances, and the combine families close over that catalog).
type RateSet struct {
	Comp     *content.CompRate
	Sanc     *content.SancRate
	Quests   *content.QuestRates
	Catalog  combine.Catalog
	Families map[protocol.Type]CombineFamily
}

// effectiveDropRatePct is the drop rate in force right now: the GM rate
// ("+set droprate", 0 = 100) halved while the Kefra is alive, like the EXP
// (ExpEvents.KefraLive is the legacy name: true means defeated). Not in the
// legacy, which only halves EXP.
func (d *Dispatcher) effectiveDropRatePct() int {
	pct := d.dropRatePct
	if pct <= 0 {
		pct = 100
	}
	if !d.expEvents.KefraLive {
		pct = max(pct/2, 1)
	}
	return pct
}

// reloadRates is "+set reloadfile" for the rate tables (imple.cpp:251-264
// ReadSancRate/ReadQuestsRate/ReadCompRate). A failed read keeps every table as
// it was, so a typo in a file never leaves the server half-reloaded.
// shortcut: reads three small files inside the game loop; move it behind w.Go if
// the files ever grow.
func (d *Dispatcher) reloadRates(w *world.World, s *world.Session) {
	if d.reloadRateSet == nil {
		d.sendClientMessage(w, s, "RELOAD FILE: sem diretorio de conteudo (-content)")
		return
	}
	rs, err := d.reloadRateSet()
	if err != nil {
		d.log.Warn("gm reload rates failed", "account", s.AccountName, "err", err)
		d.sendClientMessage(w, s, "RELOAD FILE FALHOU: "+err.Error())
		return
	}
	d.compRate, d.sancRate, d.questRates = rs.Comp, rs.Sanc, rs.Quests
	d.combineCatalog, d.odinCatalog = rs.Catalog, rs.Catalog
	for ty, fam := range rs.Families {
		d.combineFamilies[ty] = fam
	}
	d.log.Info("gm reload rates", "account", s.AccountName)
	d.sendClientMessage(w, s, "SET RELOAD FILE")
}
