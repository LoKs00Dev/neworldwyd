package handler

import "testing"

// TestExpHold: a death banks the loss in ExpHold instead of taking EXP
// (MobKilled.cpp:3248-3256, capped at the EXP held), and kill EXP pays the debt
// before reaching Exp (MobKilled.cpp:557-571).
func TestExpHold(t *testing.T) {
	d, w, s, e := startOnePlayer(t)
	runInLoop(t, w, func() {
		d.expRatePct = 0
		e.Level, e.ClassMaster, e.Exp, e.ExpHold = 50, classMasterMortal, 1_000_000, 0

		d.bankDeathExp(e, 500)
		if e.Exp != 1_000_000 || e.ExpHold != 500 {
			t.Fatalf("death: exp %d hold %d, want 1000000/500", e.Exp, e.ExpHold)
		}
		d.applyMobExp(w, s, e, 300) // all of it pays the debt
		if e.Exp != 1_000_000 || e.ExpHold != 200 {
			t.Fatalf("partial pay: exp %d hold %d, want 1000000/200", e.Exp, e.ExpHold)
		}
		d.applyMobExp(w, s, e, 500) // 200 clears the debt, 300 reaches Exp
		if e.Exp != 1_000_300 || e.ExpHold != 0 {
			t.Fatalf("pay off: exp %d hold %d, want 1000300/0", e.Exp, e.ExpHold)
		}

		e.Exp = 100
		d.bankDeathExp(e, 500) // never more than the EXP held
		if e.ExpHold != 100 {
			t.Fatalf("capped death: hold %d, want 100", e.ExpHold)
		}
	})
}
