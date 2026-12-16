package handler

import (
	"io"
	"log/slog"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestCreateMobGMTag: only an admin-account player carries the [GM] prefix on the wire name.
func TestCreateMobGMTag(t *testing.T) {
	d := New(Config{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	for _, tt := range []struct {
		gm   bool
		want string
	}{{false, "LoKS"}, {true, "[GM] LoKS"}} {
		e := &world.Entity{ID: 5, Name: "LoKS", GMTag: tt.gm}
		if got := d.createMobFrom(e, 0).Name; got != tt.want {
			t.Errorf("GMTag=%v name = %q, want %q", tt.gm, got, tt.want)
		}
	}
}
