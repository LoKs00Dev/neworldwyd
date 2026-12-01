package handler

import (
	"bytes"
	"errors"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// An NPC item with EF_DONATE costs account donate, never gold: selling Cosmo
// Energia for its catalog gold price (0) handed out free donate.
func TestBuyDonateShopItem(t *testing.T) {
	const item = int16(1100) // taxShopTemplate stock
	tests := []struct {
		name     string
		ok       bool
		err      error
		wantItem int16
		wantText string
	}{
		{name: "spends donate and delivers", ok: true, wantItem: item},
		{name: "not enough donate", ok: false, wantText: "Voc\xea precisa de 200 donate"},
		{name: "db error delivers nothing", err: errors.New("down"), wantText: cashChargeErr},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &donateDB{fakeDB: perzenDB(0), ok: tt.ok, err: tt.err}
			db.loadResult.Coin = 5000
			addr, d, w, _ := startKefraServer(t, db)
			c := enterWorld(t, addr)
			defer c.Close()
			var npc int
			runInLoop(t, w, func() {
				npc = w.SpawnMob(taxShopTemplate(), 6, 5)
				d.itemPrices = map[int]int32{int(item): 0}
				d.itemEffects = map[int][]content.BaseEffect{int(item): {{Eff: efDonate, Val: 200}}}
			})
			drainRaw(t, c)

			send(t, c, protocol.MsgBuy, shopBody(npc, 0, 3))
			if tt.wantText != "" {
				if body := expect(t, c, protocol.MsgMessagePanel); !bytes.Contains(body, []byte(tt.wantText)) {
					t.Errorf("panel = %q, want %q", body, tt.wantText)
				}
			} else if body := expect(t, c, protocol.MsgSendItem); int16(le16(body[4:6])) != item {
				t.Errorf("sent item = %d, want %d", le16(body[4:6]), item)
			}
			runInLoop(t, w, func() {
				s, e := w.SessionByName("Hero")
				if s.Mode != world.UserPlay || e.Coin != 5000 || e.Carry[3].Index != tt.wantItem {
					t.Errorf("mode %d coin %d carry %d, want play 5000 %d", s.Mode, e.Coin, e.Carry[3].Index, tt.wantItem)
				}
			})
			db.mu.Lock()
			defer db.mu.Unlock()
			if len(db.amounts) != 1 || db.amounts[0] != -200 {
				t.Fatalf("amounts = %v, want one -200", db.amounts)
			}
			if it, ok := savedSlot(db.saves[0].Carry, 3); !ok || it.Index != item {
				t.Errorf("purchase save Carry[3] = %+v, want the bought item", it)
			}
		})
	}
}
