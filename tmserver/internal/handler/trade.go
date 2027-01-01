package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// maxTradeSlot is the absolute upper bound for normal player carry slots. The
// per-character active limit may be lower when Bolsa do Andarilho is inactive.
const maxTradeSlot = maxUnlockedCarry

// tradeEmptyPos marks an unused offer entry (the legacy char InvenPos = -1).
const tradeEmptyPos = 0xFF

// maxTradeCoin is the legacy 2G ceiling on a trade amount and on either side's
// resulting gold (_MSG_Trade.cpp: TradeMoney > 2000000000, _NN_Cant_get_more_than_2G).
const maxTradeCoin = 2_000_000_000

// Swap refusals for the other side (Language.txt 84/85/87), Windows-1252 bytes.
const (
	msgOpponentNoMoney = "A contraparte n\xe3o possui gold suficiente."                                           // _NN_Opponent_Havent_Money
	msgEachNoSpace     = "Ambos os lados n\xe3o possuem espa\xe7o suficiente pra receber o item."                 // _NN_Each_Of_You_Havent_Space
	msgOpponentNoSpace = "A contraparte n\xe3o possui espa\xe7o no invent\xe1rio para realizar transa\xe7\xf5es." // _NN_Opponent_Have_No_Space_To
)

// trade handles _MSG_Trade (0x0383), porting the legacy flow in
// TMSrv/_MSG_Trade.cpp:
//
//   - every accepted offer is forwarded to the opponent with ID = opponent and
//     OpponentID = sender, which is what opens/updates the opponent's window;
//   - an offer change resets MyCheck on both sides; an already-offered item or a
//     non-zero amount cannot change (append-only, anti item-swap);
//   - the first MyCheck answers the sender with _MSG_CNFCheck and forwards the
//     checked offer; the second performs the atomic swap, re-sends both carries
//     (_MSG_UpdateCarry carries Coin too), persists both and closes the trade.
//
// Any validation failure cancels the trade (_MSG_QuitTrade to both linked sides).
// Divergence from the legacy: a failed swap (space/gold) cancels the trade
// instead of leaving both windows checked.
func (d *Dispatcher) trade(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	e := w.Entity(s.Conn)
	if e == nil || e.HP == 0 || s.Mode != world.UserPlay {
		w.AddCrackError(s, 5, 18)
		d.rejectTrade(w, s)
		return
	}
	var body protocol.MsgTradeBody
	if err := body.Decode(payload); err != nil {
		d.rejectTrade(w, s)
		return
	}
	opp := int(body.OpponentID)
	other := w.Session(opp)
	oe := w.Entity(opp)
	if opp <= 0 || opp >= world.MaxUser || opp == s.Conn || other == nil || oe == nil || other.Mode != world.UserPlay {
		d.rejectTrade(w, s)
		return
	}
	if body.TradeMoney < 0 || body.TradeMoney > maxTradeCoin || body.TradeMoney > e.Coin {
		d.rejectTrade(w, s)
		return
	}
	offer, ok := d.tradeOffer(e, &body)
	if !ok {
		d.rejectTrade(w, s)
		return
	}
	// Either side in PK mode or blocking whispers ends the trade, telling both.
	if refusal := tradeModeRefusal(s, other, e, oe); refusal != "" {
		d.sendClientMessage(w, s, refusal)
		d.sendClientMessage(w, other, refusal)
		d.rejectTrade(w, s)
		return
	}
	if !guildTradeAllowed(&offer, e, oe) {
		// _MSG_Trade.cpp:146-178: both sides are told, then the trade is torn down.
		d.sendClientMessage(w, s, onlyWithGuildMaster)
		d.sendClientMessage(w, other, onlyWithGuildMaster)
		d.rejectTrade(w, s)
		return
	}
	linked := other.Trade.Active && other.Trade.OpponentID == s.Conn
	if linked && !tradeOfferHeld(oe, &other.Trade) {
		d.rejectTrade(w, s) // the opponent's offered item moved or changed
		return
	}

	if s.Trade.Active {
		if s.Trade.OpponentID != opp {
			d.rejectTrade(w, s) // _NN_Already_Trading
			return
		}
		for i := range s.Trade.Items {
			if s.Trade.Items[i].Index != 0 && (s.Trade.Items[i] != offer.Items[i] || s.Trade.InvenPos[i] != offer.InvenPos[i]) {
				d.rejectTrade(w, s)
				return
			}
		}
		if s.Trade.Money != 0 && s.Trade.Money != offer.Money {
			d.rejectTrade(w, s)
			return
		}
	}

	if other.Trade.Active && !linked {
		d.rejectTrade(w, s) // the opponent is trading with someone else
		return
	}

	if body.MyCheck == 1 {
		// Checking is only valid on the exact offer the opponent already saw.
		if !linked || !s.Trade.Active || s.Trade.Items != offer.Items || s.Trade.InvenPos != offer.InvenPos || s.Trade.Money != offer.Money {
			d.rejectTrade(w, s)
			return
		}
		s.Trade.Confirmed = true
		if !other.Trade.Confirmed {
			w.Send(s, protocol.MsgCNFCheck, nil)
			d.forwardTrade(w, s, other)
			return
		}
		d.executeSwap(w, s, other)
		return
	}

	offer.Active = true
	offer.OpponentID = opp
	s.Trade = offer
	other.Trade.Confirmed = false
	d.forwardTrade(w, s, other)
}

// rejectTrade cancels s's trade after a refused _MSG_Trade. Unlike removeTrade it
// also answers a sender that had no trade recorded yet, so a refused first offer
// still closes the window the client opened locally (the legacy RemoveTrade
// always signals _MSG_QuitTrade to conn).
func (d *Dispatcher) rejectTrade(w *world.World, s *world.Session) {
	silent := !s.Trade.Active && s.AutoTrade == nil && s.TradeMode == 0
	d.removeTrade(w, s)
	if silent {
		w.Send(s, protocol.MsgQuitTrade, nil)
	}
}

// tradeOffer normalises and validates the offer in body against e's carry. An
// entry is used when its InvenPos is a slot and its item is set; the item must
// match the carry item exactly (the legacy memcmp) and not be EF_NOTRADE, and no
// slot may repeat.
func (d *Dispatcher) tradeOffer(e *world.Entity, body *protocol.MsgTradeBody) (world.TradeState, bool) {
	t := world.TradeState{Money: body.TradeMoney}
	var used [world.MaxCarry]bool
	for i := 0; i < protocol.MaxTrade; i++ {
		pos := int(body.InvenPos[i])
		if pos == tradeEmptyPos || body.Item[i].Index == 0 {
			t.InvenPos[i] = tradeEmptyPos
			continue
		}
		if pos >= maxTradeSlot || !carrySlotAccessible(e, pos) || used[pos] || e.Carry[pos].Empty() || !sameItem(body.Item[i], e.Carry[pos]) {
			return world.TradeState{}, false
		}
		if d.itemAbility(e.Carry[pos], efNoTrade) != 0 || boundFairy(e.Carry[pos].Index) {
			return world.TradeState{}, false
		}
		used[pos] = true
		t.Items[i] = e.Carry[pos]
		t.InvenPos[i] = uint8(pos)
		t.Slots = append(t.Slots, pos)
	}
	return t, true
}

// tradeOfferHeld reports whether every item of a recorded offer is still in the
// carry slot it was offered from (anti item-swap during confirmation).
func tradeOfferHeld(e *world.Entity, t *world.TradeState) bool {
	for i := range t.Items {
		if t.Items[i].Index == 0 {
			continue
		}
		pos := int(t.InvenPos[i])
		if pos >= maxTradeSlot || !carrySlotAccessible(e, pos) || e.Carry[pos] != t.Items[i] {
			return false
		}
	}
	return true
}

// forwardTrade sends from's recorded offer to its opponent in the classic
// MSG_Trade layout, with OpponentID = from (legacy: m->ID = OpponentID;
// m->OpponentID = conn; AddMessage).
func (d *Dispatcher) forwardTrade(w *world.World, from, to *world.Session) {
	var body protocol.MsgTradeBody
	for i := range from.Trade.Items {
		body.Item[i] = wireFromItem(from.Trade.Items[i])
		body.InvenPos[i] = from.Trade.InvenPos[i]
	}
	body.TradeMoney = from.Trade.Money
	if from.Trade.Confirmed {
		body.MyCheck = 1
	}
	body.OpponentID = uint16(from.Conn)
	w.Send(to, protocol.MsgTrade, body.Encode())
}

// executeSwap transfers both confirmed offers atomically (validate-all-then-
// apply-all, legacy BASE_CanTrade): each side's offered slots are emptied, the
// incoming items fill the first free accessible slots, and gold moves both ways.
// Any shortfall rolls back and cancels the trade. On success both carries are
// re-sent (_MSG_UpdateCarry, with Coin), both characters are persisted, and the
// trade is closed on both sides (_MSG_QuitTrade), as SendCarry + SaveUser +
// RemoveTrade in the legacy.
func (d *Dispatcher) executeSwap(w *world.World, a, b *world.Session) {
	ea, eb := w.Entity(a.Conn), w.Entity(b.Conn)
	if ea == nil || eb == nil || !tradeOfferHeld(ea, &a.Trade) || !tradeOfferHeld(eb, &b.Trade) {
		d.removeTrade(w, a)
		return
	}
	// _MSG_Trade.cpp:288-299: the short side and its opponent each get their text.
	for _, p := range [][2]*world.Session{{a, b}, {b, a}} {
		if p[0].Trade.Money > w.Entity(p[0].Conn).Coin {
			d.notify(w, p[0], NoticeNotEnoughMoney)
			d.sendClientMessage(w, p[1], msgOpponentNoMoney)
			d.removeTrade(w, a)
			return
		}
	}
	coinA := int64(ea.Coin) - int64(a.Trade.Money) + int64(b.Trade.Money)
	coinB := int64(eb.Coin) - int64(b.Trade.Money) + int64(a.Trade.Money)
	if coinA > maxTradeCoin || coinB > maxTradeCoin {
		if coinA > maxTradeCoin { // _MSG_Trade.cpp:241-420: the refusal is announced
			d.notify(w, a, NoticeCantGetMore2G)
		}
		if coinB > maxTradeCoin {
			d.notify(w, b, NoticeCantGetMore2G)
		}
		d.removeTrade(w, a)
		return
	}

	aItems := takeItems(ea, a.Trade.Slots)
	bItems := takeItems(eb, b.Trade.Slots)
	if freeCarry(eb) < len(aItems) || freeCarry(ea) < len(bItems) {
		noRoomA, noRoomB := freeCarry(ea) < len(bItems), freeCarry(eb) < len(aItems)
		putBack(ea, a.Trade.Slots, aItems) // not enough room → rollback
		putBack(eb, b.Trade.Slots, bItems)
		switch { // _MSG_Trade.cpp:308-326
		case noRoomA && noRoomB:
			d.sendClientMessage(w, a, msgEachNoSpace)
			d.sendClientMessage(w, b, msgEachNoSpace)
		case noRoomA:
			d.notify(w, a, NoticeNoSpaceToTrade)
			d.sendClientMessage(w, b, msgOpponentNoSpace)
		default:
			d.sendClientMessage(w, a, msgOpponentNoSpace)
			d.notify(w, b, NoticeNoSpaceToTrade)
		}
		d.removeTrade(w, a)
		return
	}
	for _, it := range aItems {
		if dst := firstEmptyAccessibleCarry(eb); dst >= 0 {
			eb.Carry[dst] = it
		}
	}
	for _, it := range bItems {
		if dst := firstEmptyAccessibleCarry(ea); dst >= 0 {
			ea.Carry[dst] = it
		}
	}
	ea.Coin = int32(coinA)
	eb.Coin = int32(coinB)
	d.log.Info("trade completed", "conn", a.Conn, "opponent", b.Conn,
		"items", len(aItems), "opponentItems", len(bItems), "coin", a.Trade.Money, "opponentCoin", b.Trade.Money)

	d.sendCarry(w, a, ea)
	d.sendCarry(w, b, eb)
	w.SaveCharacterAsync(a)
	w.SaveCharacterAsync(b)
	d.removeTrade(w, a)
}

// quitTrade handles _MSG_QuitTrade (0x0384): cancel the trade.
func (d *Dispatcher) quitTrade(w *world.World, s *world.Session, _ protocol.Header, _ []byte) {
	if e := w.Entity(s.Conn); e == nil || e.HP <= 0 || s.Mode != world.UserPlay {
		w.AddCrackError(s, 10, 17)
	}
	d.removeTrade(w, s)
}

// removeTrade cancels any active trade on s and its opponent, notifying both.
// It is also the anti-dup hook called when a player drops/uses/attacks mid-trade.
func (d *Dispatcher) removeTrade(w *world.World, s *world.Session) {
	// RemoveTrade in the original also closes an open personal shop (Server.cpp:8124);
	// this is what makes walking/buying/item-ops/quit-trade tear the stall down.
	d.closeAutoTrade(w, s)
	if !s.Trade.Active {
		return
	}
	opp := s.Trade.OpponentID
	s.Trade = world.TradeState{}
	w.Send(s, protocol.MsgQuitTrade, nil)
	if other := w.Session(opp); other != nil && other.Trade.OpponentID == s.Conn {
		other.Trade = world.TradeState{}
		w.Send(other, protocol.MsgQuitTrade, nil)
	}
}

// sameItem reports whether a wire item equals the inventory item (the memcmp
// used to detect an item swapped in during confirmation).
func sameItem(wi protocol.WireItem, it world.Item) bool {
	if wi.Index != it.Index {
		return false
	}
	for i := 0; i < 3; i++ {
		if wi.Effects[i].Effect != it.Effects[i].Effect || wi.Effects[i].Value != it.Effects[i].Value {
			return false
		}
	}
	return true
}

func freeCarry(e *world.Entity) int {
	return freeAccessibleCarry(e)
}

func tradeSlotsAccessible(e *world.Entity, slots []int) bool {
	for _, sl := range slots {
		if sl < 0 || sl >= maxTradeSlot || !carrySlotAccessible(e, sl) || e.Carry[sl].Empty() {
			return false
		}
	}
	return true
}

// takeItems removes the items at the given carry slots, returning them aligned to
// slots (so putBack can restore them on rollback).
func takeItems(e *world.Entity, slots []int) []world.Item {
	out := make([]world.Item, len(slots))
	for i, sl := range slots {
		if sl >= 0 && sl < world.MaxCarry {
			out[i] = e.Carry[sl]
			e.Carry[sl] = world.Item{}
		}
	}
	return out
}

func putBack(e *world.Entity, slots []int, items []world.Item) {
	for i, sl := range slots {
		if sl >= 0 && sl < world.MaxCarry {
			e.Carry[sl] = items[i]
		}
	}
}

const onlyWithGuildMaster = "Transa\xe7\xe3o dispon\xedvel somente para Mestre de Guilda." // _NN_Only_With_Guild_Master (81)

// Relay to the opponent: _MSG_Trade.cpp:421-426.
// guildTradeAllowed ports the guild-item rules of _MSG_Trade.cpp:146-178 for the
// offer being sent: 747/3993/3994 never trade; the guild items 446, 508, 522 and
// 526-537 trade only when the guild stamped on the item (effects 56/57) is the
// guild of one of the two players AND that player holds a guild rank
// (GuildLevel != 0), so a leader or sub-leader can hand a medal to a plain
// member of the same guild but two plain members cannot. Medal 509 is not part
// of the legacy rule and trades freely.
func guildTradeAllowed(offer *world.TradeState, me, opp *world.Entity) bool {
	for _, it := range offer.Items {
		switch idx := int(it.Index); {
		case idx == 747 || idx == 3993 || idx == 3994:
			return false
		case idx == 446 || idx == 508 || idx == 522 || (idx >= 526 && idx <= 537):
			g := itemGuild(it)
			if (g != int32(me.Guild) || me.GuildLevel == 0) && (g != int32(opp.Guild) || opp.GuildLevel == 0) {
				return false
			}
		}
	}
	return true
}
