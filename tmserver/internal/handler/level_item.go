package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

const msgLevelItemArrived = "Chegou um item no Guarda de Carga." // _NN_Item_Arrived (272)

// levelItemKey indexes the LevelItem.txt table by class (0-3), build and level.
type levelItemKey struct{ class, build, level int }

// buildLevelItems indexes the table. Build slots: 1 STR, 2 INT, 3 DEX are the
// file's typed rows; 0 holds the class-wide rows (types 0 and 4); class -1 /
// build -1 holds the rows for every class (type -1).
func buildLevelItems(rows []content.LevelItem) map[levelItemKey]world.Item {
	if len(rows) == 0 {
		return nil
	}
	out := make(map[levelItemKey]world.Item)
	for _, r := range rows {
		item := world.Item{Index: r.Index}
		for k, ef := range r.Effects {
			item.Effects[k] = world.Effect{Effect: ef[0], Value: ef[1]}
		}
		classes := []int{r.Class}
		if r.Class == 4 {
			classes = []int{0, 1, 2, 3}
		}
		build := r.Type
		switch {
		case r.Type == -1:
			classes, build = []int{-1}, -1
		case r.Type == 4:
			build = 0
		case r.Type < 0 || r.Type > 4:
			continue
		}
		for _, c := range classes {
			if c < -1 || c > 3 {
				continue
			}
			out[levelItemKey{c, build, r.Level}] = item // a later duplicate row wins, like the legacy overwrite
		}
	}
	return out
}

// levelItemBuild is the dominant BaseScore attribute: 1 STR, 2 INT, 3 DEX, 0
// when none beats the other three (DoItemLevel's strict comparisons, CON included).
func levelItemBuild(e *world.Entity) int {
	s, i, x, c := e.BaseStr, e.BaseInt, e.BaseDex, e.BaseCon
	switch {
	case s > i && s > x && s > c:
		return 1
	case i > s && i > x && i > c:
		return 2
	case x > s && x > i && x > c:
		return 3
	}
	return 0
}

// doItemLevel ports DoItemLevel (Server.cpp:9744): a Mortal that reaches a level
// listed in LevelItem.txt gets that item in the first free cargo slot below the
// last two (MAX_CARGO-2) plus "item arrived" in the panel. Full cargo: nothing,
// as the legacy.
//
// Divergence on purpose: the legacy maps STR→type 0, INT→1, DEX→2, else 3,
// which contradicts the file it reads (header: 1 STR, 2 INT, 3 DEX, 0 any build)
// — a STR Transknight got nothing and an INT one got the STR set, and type -1
// indexed out of bounds. This follows the file header: the build row first,
// then the class-wide row, then the every-class row.
func (d *Dispatcher) doItemLevel(w *world.World, s *world.Session, e *world.Entity, lvl int) {
	if len(d.levelItems) == 0 || s == nil || e.ClassMaster != classMasterMortal || e.Class < 0 || e.Class > 3 {
		return
	}
	cls := int(e.Class)
	item, ok := d.levelItems[levelItemKey{cls, levelItemBuild(e), lvl}]
	if !ok {
		item, ok = d.levelItems[levelItemKey{cls, 0, lvl}]
	}
	if !ok {
		item, ok = d.levelItems[levelItemKey{-1, -1, lvl}]
	}
	if !ok {
		return
	}
	cargo := w.Cargo(s.AccountID)
	if cargo == nil {
		return
	}
	slot := -1
	for i := range world.MaxCargo - 2 {
		if cargo.Items[i].Empty() {
			slot = i
			break
		}
	}
	if slot < 0 {
		d.log.Warn("level item lost: cargo full", "conn", s.Conn, "name", e.Name, "level", lvl, "item", item.Index)
		return
	}
	cargo.Items[slot] = item
	d.sendSlot(w, s, world.ItemPlaceCargo, slot, item)
	d.sendClientMessage(w, s, msgLevelItemArrived+" ["+d.itemNames[int(item.Index)]+"]")
	w.SaveCargoThen(s, func(*world.World, *world.Session) {})
	d.log.Info("level item", "conn", s.Conn, "name", e.Name, "level", lvl, "item", item.Index, "slot", slot)
}
