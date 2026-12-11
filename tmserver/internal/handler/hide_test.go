package handler

import (
	"log/slog"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// DoRemoveHide (Server.cpp:9107) is gated by class 3 and by player index.
func TestRemoveHide(t *testing.T) {
	d := New(Config{})
	w := world.New(world.Config{GridDim: 16}, slog.Default(), nil, nil)
	for _, tc := range []struct {
		name   string
		id     int
		class  uint8
		hidden bool
	}{
		{"huntress player", 1, 3, false},
		{"other class", 1, 0, true},
		{"mob", world.MaxUser, 3, true},
	} {
		e := &world.Entity{ID: tc.id, Class: tc.class}
		e.Affect[0] = world.Affect{Type: affectHide, Time: 100}
		e.Rsv = world.RsvHide
		d.removeHide(w, e)
		if got := e.HasAffect(affectHide); got != tc.hidden {
			t.Errorf("%s: affect 28 present = %v, want %v", tc.name, got, tc.hidden)
		}
		if got := e.Rsv&world.RsvHide != 0; got != tc.hidden {
			t.Errorf("%s: RsvHide = %v, want %v", tc.name, got, tc.hidden)
		}
	}
}
