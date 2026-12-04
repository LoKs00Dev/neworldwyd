package handler

import (
	"context"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// itemMasterMedal is the Medalha do Mestre: each one sold carries its own
// serial from GuildCounter (_MSG_Buy.cpp:208-231).
const (
	itemMasterMedal = 509
	efMedalRandom   = 59
)

// guildMedalSource is the persistence that owns GuildCounter; development
// persistence without it never sells the medal, like a zero counter.
type guildMedalSource interface {
	NextGuildMedal(ctx context.Context) (uint16, error)
}

// reserveGuildMedal keeps one serial ready so a purchase never waits on the
// database inside the loop. A serial unused at shutdown is skipped, which is
// harmless: only uniqueness matters.
func (d *Dispatcher) reserveGuildMedal(w *world.World) {
	src, ok := w.Persistence().(guildMedalSource)
	if !ok || d.medalSerial != 0 || d.medalBusy {
		return
	}
	d.medalBusy = true
	w.GoDetached(func() func(*world.World) {
		ctx, cancel := context.WithTimeout(context.Background(), kefraIOTimeout)
		defer cancel()
		serial, err := src.NextGuildMedal(ctx)
		return func(*world.World) {
			d.medalBusy = false
			if err != nil {
				d.log.Warn("reserve guild medal serial failed", "err", err)
				return
			}
			d.medalSerial = serial
		}
	})
}

// stampMasterMedal writes the reserved serial on a bought medal (effects 56/57
// hold the serial, 59 a random byte), consumes it and reserves the next one.
func (d *Dispatcher) stampMasterMedal(w *world.World, item *world.Item) {
	item.Effects = [3]world.Effect{
		{Effect: efHWordGuild, Value: uint8(d.medalSerial >> 8)},
		{Effect: efLWordGuild, Value: uint8(d.medalSerial)},
		{Effect: efMedalRandom, Value: uint8(w.Rand().Intn(32768))},
	}
	d.log.Info("guild medal sold", "serial", d.medalSerial)
	d.medalSerial = 0
	d.reserveGuildMedal(w)
}
