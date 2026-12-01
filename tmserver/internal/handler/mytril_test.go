package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/rng"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

type mytrilOutcome int

const (
	mytrilSuccess mytrilOutcome = iota
	mytrilDowngrade
	mytrilFail
)

// mytrilSeed finds an MSVC seed whose rolls land on want for the given rate,
// replaying useMytril's draw order.
func mytrilSeed(t *testing.T, rate int, want mytrilOutcome) uint32 {
	t.Helper()
	for seed := uint32(1); seed < 10000; seed++ {
		r := rng.NewSeeded(seed)
		roll := r.Intn(mytrilRollRange)
		if roll > mytrilRollFold {
			roll -= mytrilRollFoldAmount
		}
		got := mytrilSuccess
		if roll > rate {
			got = mytrilFail
			if r.Intn(mytrilDowngradeOdds) == 0 {
				got = mytrilDowngrade
			}
		}
		if got == want {
			return seed
		}
	}
	t.Fatalf("no seed for outcome %d", want)
	return 0
}

func TestUseMytril(t *testing.T) {
	const bar = 3027
	addr, d, w, _ := startKefraServer(t, perzenDB(bar))
	c := enterWorld(t, addr)
	defer c.Close()

	armor := func(effect, value uint8) world.Item {
		it := world.Item{Index: 1102, Effects: [3]world.Effect{{Effect: efSanc}}}
		refine.Set(&it, 10, 0) // +10 is gem-encoded, not the raw value 10
		it.Effects[1] = world.Effect{Effect: effect, Value: value}
		return it
	}
	tests := []struct {
		name      string
		vol       int
		slot      int32
		piece     world.Item
		mobType   int // EF_MOBTYPE of the piece
		outcome   mytrilOutcome
		wantValue uint8 // Effects[1].Value afterwards
		wantUsed  bool  // the bar was consumed
	}{
		{name: "damage success", vol: volMytrilDamage, slot: 2, piece: armor(efDamage, 12), mobType: 1, outcome: mytrilSuccess, wantValue: 18, wantUsed: true},
		{name: "damage downgrade", vol: volMytrilDamage, slot: 2, piece: armor(efDamage, 18), mobType: 1, outcome: mytrilDowngrade, wantValue: 12, wantUsed: true},
		{name: "damage plain fail", vol: volMytrilDamage, slot: 2, piece: armor(efDamage, 18), mobType: 1, outcome: mytrilFail, wantValue: 18, wantUsed: true},
		{name: "damage at cap refused", vol: volMytrilDamage, slot: 2, piece: armor(efDamage, 42), mobType: 1, outcome: mytrilSuccess, wantValue: 42},
		{name: "needs mobtype 1", vol: volMytrilDamage, slot: 2, piece: armor(efDamage, 12), mobType: 0, outcome: mytrilSuccess, wantValue: 12},
		{name: "needs +10", vol: volMytrilDamage, slot: 2, piece: world.Item{Index: 1102, Effects: [3]world.Effect{{}, {Effect: efDamage, Value: 12}}},
			mobType: 1, outcome: mytrilSuccess, wantValue: 12},
		{name: "defense success", vol: volMytrilDefense, slot: 3, piece: armor(efAc, 15), mobType: 1, outcome: mytrilSuccess, wantValue: 20, wantUsed: true},
		{name: "defense refuses weapons", vol: volMytrilDefense, slot: 6, piece: armor(efAc, 15), mobType: 1, outcome: mytrilSuccess, wantValue: 15},
		{name: "critical refuses weapons", vol: volMytrilCritical, slot: 6, piece: armor(efCritical2, 50), mobType: 1, outcome: mytrilSuccess, wantValue: 50},
		{name: "critical success", vol: volMytrilCritical, slot: 2, piece: armor(efCritical2, 50), mobType: 1, outcome: mytrilSuccess, wantValue: 60, wantUsed: true},
		{name: "critical on pants zeroes (legacy bug)", vol: volMytrilCritical, slot: 4, piece: armor(efCritical2, 50), mobType: 1, outcome: mytrilSuccess, wantValue: 0, wantUsed: true},
		{name: "magic at cap refused", vol: volMytrilMagic, slot: 2, piece: armor(efMagic, 14), mobType: 1, outcome: mytrilSuccess, wantValue: 14},
		{name: "magic success", vol: volMytrilMagic, slot: 2, piece: armor(efMagic, 6), mobType: 1, outcome: mytrilSuccess, wantValue: 8, wantUsed: true},
		// Nosanc(EF_MAGIC) reads 0 on an EF_MAGICADD-only piece: refused, as in the legacy.
		{name: "magicadd only refused", vol: volMytrilMagic, slot: 2, piece: armor(efMagicAdd, 6), mobType: 1, outcome: mytrilSuccess, wantValue: 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				d.itemVolatiles = map[int]int{bar: tt.vol}
				d.itemEffects = map[int][]content.BaseEffect{1102: {{Eff: efMobType, Val: int16(tt.mobType)}}}
				rate := mytrilRules[tt.vol].rate
				*w.Rand() = *rng.NewSeeded(mytrilSeed(t, rate, tt.outcome))
				s, e := w.SessionByName("Hero")
				e.Carry = [world.MaxCarry]world.Item{}
				e.Carry[0] = world.Item{Index: bar}
				e.Equip[tt.slot] = tt.piece

				body := protocol.MsgUseItemBody{SourType: world.ItemPlaceCarry, SourPos: 0, DestType: world.ItemPlaceEquip, DestPos: tt.slot}
				d.useItem(w, s, protocol.Header{}, body.Encode())

				if got := e.Equip[tt.slot].Effects[1].Value; got != tt.wantValue {
					t.Errorf("effect value = %d, want %d", got, tt.wantValue)
				}
				if used := e.Carry[0].Index == 0; used != tt.wantUsed {
					t.Errorf("bar consumed = %v, want %v", used, tt.wantUsed)
				}
			})
		})
	}
}
