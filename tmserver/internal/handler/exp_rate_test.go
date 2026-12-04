package handler

import (
	"io"
	"log/slog"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// The server-wide EXP rate scales every monster reward at applyMobExp.
func TestServerExpRate(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := New(Config{Log: log})
	w := world.New(world.Config{GridDim: 16, Now: func() uint32 { return serverTime }}, log, nil, d.Handle)
	gain := func() int64 {
		e := &world.Entity{ID: 1, ClassMaster: classMasterMortal, Level: 300}
		d.applyMobExp(w, nil, e, 200)
		return e.Exp
	}
	if got := gain(); got != 200 {
		t.Fatalf("default rate: exp = %d, want 200", got)
	}
	d.setExpRate(350)
	if got := gain(); got != 700 {
		t.Fatalf("rate 350: exp = %d, want 700", got)
	}
	for _, bad := range []int{0, -5, maxExpRatePct + 1} {
		if d.setExpRate(bad) {
			t.Fatalf("rate %d accepted", bad)
		}
	}
	if got := gain(); got != 700 {
		t.Fatalf("after refused rates: exp = %d, want 700", got)
	}
}
