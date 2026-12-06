package handler

import (
	"encoding/binary"
	"log/slog"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// A Muro de Espinhos vine is a player-made obstacle: killing it gives no EXP,
// even though the shipped npc/Vine template carries one (user request, 06/12).
func TestCreateVineGivesNoExp(t *testing.T) {
	tmpl := summonTemplate("Vine")
	binary.LittleEndian.PutUint64(tmpl[32:], 68333) // STRUCT_MOB.Exp
	d := New(Config{VineMob: tmpl})
	w := world.New(world.Config{GridDim: 16}, slog.Default(), nil, nil)

	if !d.createVine(w, &protocol.MsgAttackBody{TargetX: 4, TargetY: 4}) {
		t.Fatal("createVine rejected valid target")
	}
	id, _ := w.EntityAt(4, 4)
	if exp := w.Entity(id).Exp; exp != 0 {
		t.Fatalf("vine EXP reward = %d, want 0", exp)
	}
}
