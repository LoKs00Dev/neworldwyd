package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// _MSG_Sell.cpp:93-169: items the NPC never buys and the Huntress sale bonus.
func TestSellRules(t *testing.T) {
	d, w, npc := startCityTax(t)
	for _, tt := range []struct {
		name    string
		item    int16
		price   int32
		vol     int
		class   uint8
		skill   int32
		special int16
		sold    bool
		gain    int32
	}{
		{name: "plain sale", item: 1100, price: 400_000, sold: true, gain: 50_000},
		{name: "silver bar 1Bi pays 100mi", item: silverBar1BiIndex, price: 1_500_000_000, sold: true, gain: silverBar1BiSellPrice},
		{name: "potion is refused", item: 400, price: 400, vol: 1},
		{name: "other volatile sells", item: 1100, price: 400, vol: 2, sold: true, gain: 100},
		{name: "item 747 is refused", item: 747, price: 400},
		{name: "item 3193 is refused", item: 3193, price: 400},
		{name: "item 3194 is refused", item: 3194, price: 400},
		{name: "huntress bonus", item: 1100, price: 400_000, class: 3, skill: 0x200, special: 100, sold: true, gain: 58_000},
		{name: "huntress bonus caps at 26", item: 1100, price: 400_000, class: 3, skill: 0x200, special: 400, sold: true, gain: 63_000},
		{name: "huntress without the skill", item: 1100, price: 400_000, class: 3, special: 100, sold: true, gain: 50_000},
		{name: "other class with the bit", item: 1100, price: 400_000, class: 1, skill: 0x200, special: 100, sold: true, gain: 50_000},
		{name: "no bonus up to 1000", item: 1100, price: 4000, class: 3, skill: 0x200, special: 100, sold: true, gain: 1000},
		{name: "no bonus on 693", item: 693, price: 400_000, class: 3, skill: 0x200, special: 100, sold: true, gain: 50_000},
		// The legacy's int would overflow here; the gain must stay positive.
		{name: "huntress bonus on a huge price", item: 1100, price: 2_000_000_000, class: 3, skill: 0x200, special: 400, sold: true, gain: 315_000_000},
	} {
		runInLoop(t, w, func() {
			s, e := w.SessionByName("Hero")
			for i := range d.guildZones {
				d.guildZones[i].CityTax = 0
			}
			d.itemPrices = map[int]int32{int(tt.item): tt.price}
			d.itemVolatiles = map[int]int{int(tt.item): tt.vol}
			e.Class, e.LearnedSkill, e.Special[2] = tt.class, tt.skill, tt.special
			e.Coin, e.Carry[3] = 100, world.Item{Index: tt.item}
			d.sell(w, s, protocol.Header{}, shopBody(npc, 1, 3))
			if kept := e.Carry[3].Index == tt.item; kept == tt.sold || e.Coin != 100+tt.gain {
				t.Errorf("%s: kept %v gain %d, want sold %v gain %d", tt.name, kept, e.Coin-100, tt.sold, tt.gain)
			}
		})
	}
}

func TestSellPotionAnswers(t *testing.T) {
	db := shopDB(1234)
	db.loadResult.Carry[3] = world.Item{Index: 1100}
	addr, stop := startServerShopItems(t, db, map[int]int32{1100: 400}, map[int]int{1100: 1})
	defer stop()
	c := enterWorld(t, addr)
	defer c.Close()

	sellFrame(t, c, shopNPCID, 3)
	expectPanel(t, c, cantSellPotion)
}
