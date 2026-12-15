package handler

import (
	"strconv"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestGMGateCommands: +set cgate/ogate/ngate follow UpdateItem's transition rule
// (open <-> closed/locked only, imple.cpp:315-413) and gate/destroygate manage
// the object.
func TestGMGateCommands(t *testing.T) {
	d, w, s, _ := startOnePlayer(t)
	runInLoop(t, w, func() {
		d.runLegacyGM(w, s, "set gate 4143 100 100 0")
		var gi *world.GroundItem
		w.ForEachGroundItem(func(g *world.GroundItem) {
			if g.Item.Index == 4143 {
				gi = g
			}
		})
		if gi == nil || gi.State != world.StateOpen {
			t.Fatalf("gate not created open: %+v", gi)
		}
		id := gi.ID
		step := func(cmd string, want int16) {
			d.runLegacyGM(w, s, cmd)
			if gi.State != want {
				t.Fatalf("%q: state = %d, want %d", cmd, gi.State, want)
			}
		}
		step("set cgate "+strconv.Itoa(id), world.StateLocked)
		step("set ngate "+strconv.Itoa(id), world.StateLocked) // locked -> closed is not a legal change
		step("set ogate "+strconv.Itoa(id), world.StateOpen)
		step("set closearmia", world.StateLocked)
		step("set openarmia", world.StateOpen)
		d.runLegacyGM(w, s, "set destroygate "+strconv.Itoa(id))
		if w.GroundItem(id) != nil {
			t.Fatal("destroygate left the object")
		}
	})
}
