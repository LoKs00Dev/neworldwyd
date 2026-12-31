package handler

import (
	"encoding/binary"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// reqShopList handles _MSG_REQShopList (0x027B): the client clicked a merchant
// NPC. The shop list is the NPC's own Carry[] (SendFunc.cpp:SendShopList).
// _MSG_REQShopList.cpp: MOB.Merchant (byte 17, Entity.NPCType) 1 → ShopType 1, 19 → ShopType 3.
// Legacy: MSG_REQShopList (Basedef.h:2154-2159).
func (d *Dispatcher) reqShopList(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	if s.Mode != world.UserPlay || len(payload) < 2 {
		return
	}
	target := int(binary.LittleEndian.Uint16(payload[0:2]))
	npc := w.Entity(target)
	if npc == nil || npc.Mode == world.MobEmpty {
		return
	}
	if npc.NPCType() == 0 { // _MSG_REQShopList.cpp:40-44
		d.sendClientMessage(w, s, "Voc\xea n\xe3o \xe9 um comerciante.") // _NN_He_Is_Not_Merchant (115)
		return
	}
	// Merchant==2 is the cargo guard (Guarda-Carga): it opens the account
	// warehouse, not a buy/sell list. UNVERIFIED: the Merchant==2 tagging of the
	// Release/ NPCs is not yet confirmed by capture.
	if npc.NPCType() == 2 {
		d.openCargo(w, s)
		return
	}
	shopType := int32(1)
	if npc.NPCType() == 19 {
		shopType = 3
	}
	var list [27]protocol.SelItem
	for i := 0; i < 27; i++ {
		c := npc.Carry[protocol.ShopSlot(i)]
		list[i] = protocol.SelItem{
			Index: uint16(c.Index),
			Eff: [3][2]uint8{
				{c.Effects[0].Effect, c.Effects[0].Value},
				{c.Effects[1].Effect, c.Effects[1].Value},
				{c.Effects[2].Effect, c.Effects[2].Value},
			},
		}
	}
	// SendFunc.cpp:1513-1518: the client prices the list with the village tax.
	body := protocol.EncodeShopListBody(shopType, list, int32(d.cityTax(world.Village(npc.X, npc.Y))))
	w.SendTo(s, protocol.Header{Type: protocol.MsgShopList, ID: protocol.IDScene}, body)
	d.log.Info("shop opened", "conn", s.Conn, "npc", target, "merchant", npc.NPCType())
}

// buy handles _MSG_Buy (0x0379): purchase a shop item from an NPC. Only the
// plain merchant (Merchant 1) in view sells (merchantInView). Price =
// itemPrices[index] plus city tax (shopPrice). The original accepts
// Price==0 (free item) and rejects only negative prices / insufficient gold.
// Debits gold, adds the item to the player's Carry, echoes MSG_Buy (new Coin) +
// MSG_UpdateEtc.
// Legacy: MSG_Buy (Basedef.h:2124-2132).
func (d *Dispatcher) buy(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	if s.Mode != world.UserPlay || len(payload) < 6 {
		return
	}
	if e := w.Entity(s.Conn); e == nil || e.HP <= 0 {
		w.AddCrackError(s, 10, 21) // dead buyer (_MSG_Buy.cpp:25)
		return
	}
	if s.TradeMode != 0 || s.Trade.Active {
		d.removeTrade(w, s) // buying closes the shop or trade instead (_MSG_Buy.cpp:31-42)
		return
	}
	target := int(binary.LittleEndian.Uint16(payload[0:2]))
	npcPos := int(int16(binary.LittleEndian.Uint16(payload[2:4])))
	myPos := int(int16(binary.LittleEndian.Uint16(payload[4:6])))
	npc := w.Entity(target)
	e := w.Entity(s.Conn)
	if npc == nil || e == nil || target < world.MaxUser {
		return
	}
	if npcPos < 0 || npcPos >= world.MaxCarry || !carrySlotAccessible(e, myPos) {
		return
	}
	if !d.merchantInView(w, s, e, npc, onlyMerchantSells) {
		return
	}
	item := npc.Carry[npcPos]
	if item.Index == 0 {
		return // empty shop slot
	}
	// Destination slot occupied: re-sync the client with what is REALLY in that slot,
	// exactly as the original (_MSG_Buy.cpp:158-162). Without this the client keeps a
	// stale "empty" view (e.g. a class/body item it doesn't render in the bag) and
	// retries the same occupied slot forever — every buy silently fails (B11).
	if e.Carry[myPos].Index != 0 {
		d.log.Info("buy resync (dest occupied)", "conn", s.Conn, "npcPos", npcPos, "wantItem", item.Index, "myPos", myPos, "destItem", e.Carry[myPos].Index)
		w.Send(s, protocol.MsgSendItem, protocol.EncodeSendItemBody(protocol.ItemPlaceCarry, myPos, itemToSel(e.Carry[myPos])))
		return
	}
	priceIndex := int(item.Index) // the sub-guild look swap must not change the price (_MSG_Buy.cpp:37)
	if !stampGuildItem(&item, e) {
		d.sendClientMessage(w, s, onlyGuildMasterBuy)
		return
	}
	if cost := d.itemAbility(item, efDonate); cost > 0 {
		d.buyDonateItem(w, s, e, item, myPos, int32(cost))
		return
	}
	base, ok := d.itemPrices[priceIndex]
	village := world.Village(npc.X, npc.Y)
	price, guildShare := d.shopPrice(base, village, e.Guild)
	if !ok || base < 0 || price > int64(e.Coin) {
		d.log.Info("buy denied", "conn", s.Conn, "item", item.Index, "price", price, "gold", e.Coin)
		// Only the gold check answers (_MSG_Buy.cpp:147-151); a negative price
		// returns in silence there, and a missing price has no legacy path.
		if ok && base >= 0 {
			d.sendClientMessage(w, s, notEnoughMoney)
		}
		return
	}
	if int(item.Index) == itemMasterMedal && d.medalSerial == 0 {
		d.reserveGuildMedal(w) // no serial ready: the sale is refused, as with a zero GuildCounter
		return
	}
	e.Coin -= int32(price)
	d.creditCityTax(village, guildShare/2)
	d.creditCityTax(guildNoatum, guildShare)
	if int(item.Index) == itemMasterMedal {
		d.stampMasterMedal(w, &item)
	}
	e.Carry[myPos] = item
	d.log.Info("buy ok", "conn", s.Conn, "npcPos", npcPos, "item", item.Index, "myPos", myPos, "price", price, "gold", e.Coin)
	// Reply in the EXACT order of the original (_MSG_Buy.cpp:271-296): the MSG_Buy
	// echo (ID=ESCENE_FIELD, new Coin) first, then SendEtc, and the SendItem LAST —
	// the client commits the bought item to the bag on the SendItem, so it must arrive
	// after the buy/gold acknowledgement or the item appears one purchase behind (B?).
	echo := make([]byte, len(payload))
	copy(echo, payload)
	if len(echo) >= 12 {
		binary.LittleEndian.PutUint32(echo[8:12], uint32(e.Coin)) // Coin @body8
	}
	w.SendTo(s, protocol.Header{Type: protocol.MsgBuy, ID: protocol.IDScene}, echo)
	d.sendEtc(w, s, e)
	w.Send(s, protocol.MsgSendItem, protocol.EncodeSendItemBody(protocol.ItemPlaceCarry, myPos, itemToSel(item)))
	// _MSG_Buy.cpp:302-310: an event NPC leaves after POTIONCOUNT sales of the
	// potions 787/481, and the 259/230 look is a one-sale NPC.
	if item.Index == 787 || item.Index == 481 {
		npc.PotionCount++
		if npc.PotionCount > potionCount {
			w.RemoveGeneratorMob(target, 3)
			return
		}
	}
	if face := mobFace(npc); face == 259 || face == 230 {
		w.RemoveGeneratorMob(target, 3)
	}
}

// potionCount is POTIONCOUNT (Server.cpp:629), the sales an event NPC makes of 787/481.
const potionCount = 10

const (
	silverBar1BiIndex     = 4011
	silverBar1BiSellPrice = 100_000_000
)

// merchantInView is the gate _MSG_Buy.cpp:55-64 and _MSG_Sell.cpp:103-112 share:
// only Merchant 1 trades items. Every other NPC with a Merchant tag (the skill
// master 19, quest NPCs 100+) still opens its own window through REQShopList,
// but its Carry is not for sale — buying from the Foema skill master handed out
// the skill as a free item (#391). An NPC out of GetInView range (±VIEWGRIDX)
// closes the shop instead. Reports whether the trade may go on.
func (d *Dispatcher) merchantInView(w *world.World, s *world.Session, e, npc *world.Entity, refusal string) bool {
	if npc.NPCType() != 1 {
		d.sendClientMessage(w, s, refusal)
		return false
	}
	if chebyshev(e.X, e.Y, npc.X, npc.Y) > world.NoViewRange {
		w.SendTo(s, protocol.Header{Type: protocol.MsgCloseShop, ID: protocol.IDScene}, nil)
		return false
	}
	return true
}

// itemToSel converts a world inventory item to the wire STRUCT_ITEM form.
func itemToSel(it world.Item) protocol.SelItem {
	return protocol.SelItem{
		Index: uint16(it.Index),
		Eff: [3][2]uint8{
			{it.Effects[0].Effect, it.Effects[0].Value},
			{it.Effects[1].Effect, it.Effects[1].Value},
			{it.Effects[2].Effect, it.Effects[2].Value},
		},
	}
}

// sellPrice is what an NPC pays for an item of this catalog price
// (_MSG_Sell.cpp:143-153).
func sellPrice(price int32) int32 {
	sp := price / 4
	if sp > 10000 {
		return sp / 2
	}
	if sp > 5000 {
		return 2 * sp / 3
	}
	return sp
}

// sell handles _MSG_Sell (0x037A): sell a Carry item to an NPC. Only the plain
// merchant in view buys (merchantInView), except for a Huntress with the
// 0x1000 skill, who sells anywhere (_MSG_Sell.cpp:94-95). Potions and items
// 747/3193/3194 are never bought. Sell price = Price/4 (→/2 if >10000, →*2/3 if
// 5000<x<=10000), plus the Huntress bonus, minus city tax. Credits gold
// up to 2G, clears the slot, echoes MSG_Sell + MSG_UpdateEtc. Only MyType=1
// (Carry) for now.
// Legacy: MSG_Sell (Basedef.h:2135-2141).
func (d *Dispatcher) sell(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	if s.Mode != world.UserPlay || len(payload) < 6 {
		return
	}
	if e := w.Entity(s.Conn); e == nil || e.HP <= 0 {
		w.AddCrackError(s, 10, 23) // dead seller (_MSG_Sell.cpp:25)
		return
	}
	if s.Trade.Active {
		d.removeTrade(w, s) // selling cancels an open trade instead (_MSG_Sell.cpp:32)
		return
	}
	target := int(binary.LittleEndian.Uint16(payload[0:2]))
	myType := int(int16(binary.LittleEndian.Uint16(payload[2:4])))
	myPos := int(int16(binary.LittleEndian.Uint16(payload[4:6])))
	npc := w.Entity(target)
	e := w.Entity(s.Conn)
	if e == nil {
		return
	}
	// The sold item may sit in the equipment (slots 1-15), the inventory or the
	// account cargo (_MSG_Sell.cpp:41-91, GetItemPointer).
	var it *world.Item
	switch myType {
	case protocol.ItemPlaceEquip:
		if myPos > 0 && myPos < world.MaxEquip {
			it = &e.Equip[myPos]
		}
	case protocol.ItemPlaceCarry:
		if carrySlotAccessible(e, myPos) {
			it = &e.Carry[myPos]
		}
	case protocol.ItemPlaceCargo:
		if s.TradeMode != 0 { // _MSG_Sell.cpp:38
			d.notify(w, s, NoticeCantAutoTrade)
			return
		}
		if cargo := w.Cargo(s.AccountID); cargo != nil && myPos >= 0 && myPos < world.MaxCargo {
			it = &cargo.Items[myPos]
		}
	}
	if it == nil {
		return
	}
	index := it.Index
	if index == 747 || index == 3193 || index == 3194 {
		return // _MSG_Sell.cpp:93: never bought, no answer
	}
	// Shift+right-click with Prateada/Dourada equipped: the client sends merchant 0
	// (TMFieldScene.cpp case 890); inventory only.
	fairy := e.Equip[fairyEquipSlot].Index
	fairySale := target == 0 && myType == protocol.ItemPlaceCarry && (fairy == itemFadaPrateada || fairy == itemFadaDourada)
	if !fairySale && (e.Class != 3 || e.LearnedSkill&0x1000 == 0) {
		if npc == nil || target < world.MaxUser || !d.merchantInView(w, s, e, npc, onlyMerchantBuyYours) {
			return
		}
	}
	if index == 0 {
		return
	}
	if boundFairy(index) {
		d.sendClientMessage(w, s, cantMoveItem)
		return
	}
	if d.itemVolatiles[int(index)] == 1 {
		d.sendClientMessage(w, s, cantSellPotion)
		return
	}
	sp := sellPrice(d.itemPrices[int(index)])
	// Huntress sale bonus, skill 0x200 (_MSG_Sell.cpp:155-169): +12% to +26%.
	if sp > 1000 && (index < 693 || index > 695) && e.Class == 3 && e.LearnedSkill&0x200 != 0 {
		if bonus := min(int(e.Special[2])/10+6, 26); bonus >= 5 {
			sp = int32(int64(bonus/2+50) * int64(sp) / 50)
		}
	}
	// Barra de Prata (1Bi): compra a 1,5 bi, mas o NPC paga só 100 mi (pedido do usuário).
	if index == silverBar1BiIndex {
		sp = silverBar1BiSellPrice
	}
	// The village is the merchant's; a Huntress selling without one pays where she
	// stands (the legacy reads whatever entity the client named).
	village := world.Village(e.X, e.Y)
	if npc != nil && target >= world.MaxUser {
		village = world.Village(npc.X, npc.Y)
	}
	if tax := int64(d.cityTax(village)); tax > 0 && tax <= 30 {
		full := int64(sp)
		sp = int32(full * (100 - tax) / 100)
		cut := (full - int64(sp)) / 2 / 2
		d.creditCityTax(village, cut)
		d.creditCityTax(guildNoatum, cut)
	}
	e.Coin = int32(min(int64(e.Coin)+int64(sp), maxTradeCoin))
	*it = world.Item{}
	d.log.Info("sell ok", "conn", s.Conn, "place", myType, "slot", myPos, "gain", sp, "gold", e.Coin)
	w.SendTo(s, protocol.Header{Type: protocol.MsgSell, ID: protocol.IDScene}, payload)
	// Clear the sold slot on the client (sIndex 0) + refresh gold.
	w.Send(s, protocol.MsgSendItem, protocol.EncodeSendItemBody(myType, myPos, protocol.SelItem{}))
	switch myType {
	case protocol.ItemPlaceEquip:
		d.refreshEquip(w, s, e) // SendEquip + the lost gear's stats (_MSG_Sell.cpp:231)
	case protocol.ItemPlaceCargo:
		w.SaveCargoThen(s, func(*world.World, *world.Session) {})
	}
	d.sendEtc(w, s, e)
}

const onlyGuildMasterBuy = "Somente o Mestre de Guilda pode comprar." // _NN_Only_Guild_Master_Can_Buy_It (114)

// stampGuildItem marks the guild items an NPC sells with the buyer's guild
// (_MSG_Buy.cpp:165-206): scroll 446, medal 508 and the vice/captain medals
// 526-531 need a guild rank (526-531 at least 2) and carry effects 56/57 (guild
// id) — 508 also effect 85 and the sub-guild look 532-534 of the worn Equip[12].
// It reports false when the buyer may not buy the item.
//
// Medalha do Mestre 509 is stamped apart (stampMasterMedal). The legacy also writes
// the guild id's low byte into both effects,
// here the id is split high/low so itemGuild reads it back.
func stampGuildItem(item *world.Item, e *world.Entity) bool {
	idx := int(item.Index)
	if idx != 508 && idx != 446 && (idx < 526 || idx > 531) {
		return true
	}
	if e.GuildLevel == 0 || (e.GuildLevel < 2 && idx >= 526 && idx <= 531) {
		return false
	}
	item.Effects[0] = world.Effect{Effect: efHWordGuild, Value: uint8(e.Guild >> 8)}
	item.Effects[1] = world.Effect{Effect: efLWordGuild, Value: uint8(e.Guild)}
	if idx == 508 {
		sub := 0
		if w := int(e.Equip[12].Index); w >= 526 && w <= 537 {
			sub = (w-526)%3 + 1
		}
		item.Effects[2] = world.Effect{Effect: 85, Value: uint8(sub)}
		if sub >= 1 && sub <= 3 {
			item.Index = int16(sub + 531)
		}
	}
	return true
}
