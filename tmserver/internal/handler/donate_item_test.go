package handler

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// donateDB records RedeemDonateItem calls and answers with ok/err.
type donateDB struct {
	*fakeDB
	ok  bool
	err error

	mu      sync.Mutex
	amounts []int32
	saves   []world.CharacterSave
}

func (db *donateDB) RedeemDonateItem(_ context.Context, amount int32, save world.CharacterSave) (int32, bool, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.amounts = append(db.amounts, amount)
	db.saves = append(db.saves, save)
	return amount, db.ok, db.err
}

func TestUseDonateItem(t *testing.T) {
	const item = 3393
	tests := []struct {
		name       string
		ok         bool
		err        error
		donate     int16 // catalog EF_DONATE; 0 = none
		wantCalls  int
		wantCarry  int16
		wantAmount uint8 // remaining EF_AMOUNT on Carry[0]
		wantText   string
	}{
		{name: "credits and consumes one", ok: true, donate: 100, wantCalls: 1, wantCarry: item, wantAmount: 1, wantText: cashChargeOk},
		{name: "db refusal keeps the item", ok: false, donate: 100, wantCalls: 1, wantCarry: item, wantAmount: 2, wantText: cashChargeErr},
		{name: "db error keeps the item", err: errors.New("down"), donate: 100, wantCalls: 1, wantCarry: item, wantAmount: 2, wantText: cashChargeErr},
		{name: "no EF_DONATE is refused", donate: 0, wantCalls: 0, wantCarry: item, wantAmount: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &donateDB{fakeDB: perzenDB(0), ok: tt.ok, err: tt.err}
			db.loadResult.Carry[0] = world.Item{Index: item, Effects: [3]world.Effect{{Effect: efAmount, Value: 2}}}
			var effects map[int][]content.BaseEffect
			if tt.donate != 0 {
				effects = map[int][]content.BaseEffect{item: {{Eff: efDonate, Val: tt.donate}}}
			}
			addr, stop := startServerClockItems(t, db, map[int]int{item: volDonate}, effects)
			defer stop()
			c := enterWorld(t, addr)
			defer c.Close()

			useItemFrame(t, c, 0)
			if tt.wantText != "" {
				if body := expect(t, c, protocol.MsgMessagePanel); !bytes.Contains(body, []byte(tt.wantText)) {
					t.Errorf("panel = %q, want %q", body, tt.wantText)
				}
			}
			drainRaw(t, c)
			send(t, c, protocol.MsgCharacterLogout, nil)
			expect(t, c, protocol.MsgCNFCharacterLogout)

			db.mu.Lock()
			calls, amounts, saves := len(db.amounts), db.amounts, db.saves
			db.mu.Unlock()
			if calls != tt.wantCalls {
				t.Fatalf("RedeemDonateItem calls = %d, want %d", calls, tt.wantCalls)
			}
			if calls == 1 {
				if amounts[0] != int32(tt.donate) {
					t.Errorf("amount = %d, want %d", amounts[0], tt.donate)
				}
				// The redeemed save must already have the unit consumed.
				if it, _ := savedSlot(saves[0].Carry, 0); it.EffV1 != 1 {
					t.Errorf("redeem save Carry[0] amount = %d, want 1", it.EffV1)
				}
			}
			save, n := db.lastSavedChar()
			if n == 0 {
				t.Fatal("no save at logout")
			}
			it, _ := savedSlot(save.Carry, 0)
			if it.Index != tt.wantCarry || it.EffV1 != tt.wantAmount {
				t.Errorf("logout Carry[0] = %+v, want index %d amount %d", it, tt.wantCarry, tt.wantAmount)
			}
		})
	}
}
