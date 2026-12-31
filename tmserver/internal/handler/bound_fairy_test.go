package handler

import (
	"bytes"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestBoundFairyNotTradable: Prateada/Dourada cannot be offered in a trade.
func TestBoundFairyNotTradable(t *testing.T) {
	d := New(Config{})
	for _, idx := range []int16{itemFadaPrateada, itemFadaDourada} {
		e := &world.Entity{}
		e.Carry[0] = world.Item{Index: idx}
		var body protocol.MsgTradeBody
		body.Item[0] = protocol.WireItem{Index: idx}
		if _, ok := d.tradeOffer(e, &body); ok {
			t.Errorf("fada %d accepted in trade", idx)
		}
	}
}

// TestBoundFairyNotSold: neither an NPC sale nor a personal shop takes them.
func TestBoundFairyNotSold(t *testing.T) {
	for _, idx := range []int16{itemFadaPrateada, itemFadaDourada} {
		db := shopDB(0)
		db.loadResult.Carry[3] = world.Item{Index: idx}
		addr, stop := startServerShop(t, db, map[int]int32{int(idx): 400})
		c := enterWorld(t, addr)
		sellFrame(t, c, shopNPCID, 3)
		if panel := expect(t, c, protocol.MsgMessagePanel); !bytes.Contains(panel, []byte(cantMoveItem)) {
			t.Errorf("fada %d sell panel = %q", idx, panel)
		}
		c.Close()
		stop()

		shop := autotradeDB(idx)
		addr, stop, _ = startServerClock(t, shop)
		seller := enterWorldAs(t, addr, "tester")
		drainRaw(t, seller)
		body := protocol.MsgSendAutoTradeBody{Title: "Loja"}
		for i := range body.Slots {
			body.Slots[i].CarryPos = -1
		}
		body.Slots[0] = protocol.AutoTradeWireItem{Item: protocol.WireItem{Index: idx}, CarryPos: 0, Coin: 1000}
		send(t, seller, protocol.MsgSendAutoTrade, body.Encode())
		if panel := expect(t, seller, protocol.MsgMessagePanel); !bytes.Contains(panel, []byte(cantMoveItem)) {
			t.Errorf("fada %d shop panel = %q", idx, panel)
		}
		seller.Close()
		stop()
	}
}
