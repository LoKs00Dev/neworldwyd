package handler

import (
	"path/filepath"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestUnicornioPuroFreeWeapons: the training-grounds Unicornio_Puro gives the six
// starter weapons for 0 gold at +6 with 45 damage (20 magic on the two mage ones), and selling one back pays nothing (no free money).
func TestUnicornioPuroFreeWeapons(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	items, err := content.LoadItemList(filepath.Join("..", "..", "..", "Release", "Common", "ItemList.csv"))
	if err != nil {
		t.Fatal(err)
	}
	runInLoop(t, w, func() {
		d.itemPrices = items.Prices()
		s, e := w.SessionByName("Hero")
		npc := w.SpawnMob(npcTemplate(t, "Unicornio_Puro"), e.X+1, e.Y)
		if npc < world.MaxUser {
			t.Fatal("spawn failed")
		}
		e.Coin, e.Carry[3] = 0, world.Item{}
		for slot := 0; slot < 6; slot++ {
			want := int16(938 + slot)
			d.buy(w, s, protocol.Header{}, shopBody(npc, slot, 3))
			add := world.Effect{Effect: efDamage, Value: 45}
			if want == 940 || want == 941 {
				add = world.Effect{Effect: efMagic, Value: 20}
			}
			if got := e.Carry[3]; got.Effects[1] != add || itemSanc(got) != 6 {
				t.Fatalf("slot %d: effects %v, want +6 and %v", slot, got.Effects, add)
			}
			if e.Carry[3].Index != want || e.Coin != 0 {
				t.Fatalf("slot %d: got item %d coin %d, want item %d coin 0", slot, e.Carry[3].Index, e.Coin, want)
			}
			d.sell(w, s, protocol.Header{}, shopBody(npc, 1, 3))
			if e.Carry[3].Index != 0 || e.Coin != 0 {
				t.Fatalf("slot %d: resale left item %d and paid %d", slot, e.Carry[3].Index, e.Coin)
			}
		}
	})
}
