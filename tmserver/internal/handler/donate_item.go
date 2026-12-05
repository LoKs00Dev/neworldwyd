package handler

import (
	"context"
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// volDonate is the Cosmo Energia / Donate items' EF_VOLATILE (3393-3396, 3441;
// _MSG_UseItem.cpp:5867-5882).
const volDonate = 184

// Language.txt 404/405 (Windows-1252 bytes like the rest of the table).
const (
	cashChargeOk  = "Seu CASH foi recarregado."                // _NN_Cash_ChargeOk
	cashChargeErr = "H\xe1 um erro no recarregamento do CASH." // _NN_Cash_ChargeErr
)

const msgNeedDonate = "Voc\xea precisa de %d donate"

// buyDonateItem sells an NPC item carrying EF_DONATE for account donate instead
// of gold (_MSG_Buy.cpp:73-102). Item and debit commit in one dbServer
// transaction. The slot is reserved in memory meanwhile: UserWaitDB sessions are
// never saved on close or shutdown, so an unpaid item cannot be persisted.
func (d *Dispatcher) buyDonateItem(w *world.World, s *world.Session, e *world.Entity, item world.Item, slot int, cost int32) {
	e.Carry[slot] = item
	save := w.CharacterSaveFor(s, e)
	p := w.Persistence()
	s.Mode = world.UserWaitDB
	turn := w.SaveTurn(s.AccountID)
	w.Go(s, func() func(*world.World, *world.Session) {
		var balance int32
		var ok bool
		var err error
		turn(func() { balance, ok, err = p.RedeemDonateItem(context.Background(), -cost, save) })
		return func(w *world.World, s *world.Session) {
			s.Mode = world.UserPlay
			if err != nil || !ok {
				e.Carry[slot] = world.Item{}
				d.log.Info("buy donate denied", "conn", s.Conn, "item", item.Index, "cost", cost, "err", err)
				text := fmt.Sprintf(msgNeedDonate, cost)
				if err != nil {
					text = cashChargeErr
				}
				d.sendSlot(w, s, world.ItemPlaceCarry, slot, e.Carry[slot])
				d.sendClientMessage(w, s, text)
				return
			}
			d.sendSlot(w, s, world.ItemPlaceCarry, slot, e.Carry[slot])
			d.log.Info("buy donate ok", "conn", s.Conn, "name", e.Name, "item", item.Index, "cost", cost, "balance", balance)
		}
	})
}

// useDonateItem credits BASE_GetItemAbility(item, EF_DONATE) to the account's
// donate balance and consumes one unit. The legacy bumps pUser.Donate in memory;
// here the consumed item and the credit commit in one dbServer transaction
// (RedeemDonateItem), so a crash can neither keep the item nor lose the credit.
// UserWaitDB blocks a second use while the call is in flight.
//
// The unit is consumed in memory BEFORE the call: a disconnect mid-call runs
// the close-save with the item already gone, so no save ordering can bring the
// item back next to a committed credit (dup). A failed commit restores it.
//
// Differences: an item with no EF_DONATE is refused (the legacy consumed it for
// 0), and a failed commit keeps the item and shows _NN_Cash_ChargeErr.
func (d *Dispatcher) useDonateItem(w *world.World, s *world.Session, e *world.Entity, src int) {
	amount := d.itemAbility(e.Carry[src], efDonate)
	if amount <= 0 {
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
		return
	}
	orig := e.Carry[src]
	consumeOneItem(&e.Carry[src])
	consumed := e.Carry[src]
	save := w.CharacterSaveFor(s, e)
	p := w.Persistence()
	s.Mode = world.UserWaitDB
	turn := w.SaveTurn(s.AccountID)
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	w.Go(s, func() func(*world.World, *world.Session) {
		var balance int32
		var ok bool
		var err error
		turn(func() { balance, ok, err = p.RedeemDonateItem(context.Background(), int32(amount), save) })
		return func(w *world.World, s *world.Session) {
			s.Mode = world.UserPlay
			if err != nil || !ok {
				d.log.Warn("useitem donate failed", "conn", s.Conn, "name", e.Name, "amount", amount, "ok", ok, "err", err)
				if e.Carry[src] == consumed {
					e.Carry[src] = orig
				}
				d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
				d.sendClientMessage(w, s, cashChargeErr)
				return
			}
			d.sendClientMessage(w, s, cashChargeOk)
			d.playUnlockEmote(w, s) // SendEmotion(conn, 14, 3)
			d.log.Info("useitem donate", "conn", s.Conn, "name", e.Name, "amount", amount, "balance", balance)
		}
	})
}
