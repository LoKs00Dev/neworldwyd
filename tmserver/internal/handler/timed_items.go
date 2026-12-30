package handler

import (
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Timed fairies, costumes and premium mounts (_MSG_TradingItem.cpp:275-370,
// ProcessSecMinTimer.cpp:584-625).
const (
	costumeEquipSlot = 12

	fairyFirst, fairyLast     = 3900, 3915 // 3909/3910 in between are maps
	mountTimeFirst            = 3980
	mountTimeLast             = 3989
	costumeFirst, costumeLast = 4150, 4188

	costumeLifetime = 30 * 24 * time.Hour
	timedItemPeriod = 60 // ticks: SecCounter%120 of the 500ms timer

	efHour = 107 // ItemEffect.h, next to efWDay (the fairies' days left)
	efMin  = 108
)

func isTimedFairy(index int16) bool {
	return index >= fairyFirst && index <= fairyLast && index != 3909 && index != 3910
}

func fairyDays(index int16) uint8 {
	switch {
	case index <= 3902:
		return 3
	case index <= 3905:
		return 5
	case index <= 3911:
		return 7
	case index == 3912:
		return 15
	case index == 3913:
		return 30
	}
	return 7 // Prateada/Dourada: a Flash keeps the red fairy's time; this is for a bare one
}

// fairyMinuteEffect is the effect id of the minutes slot. Red fairies leave it
// untyped: the client calls an item with three typed effects unrefinable.
func fairyMinuteEffect(index int16) uint8 {
	switch index {
	case itemFadaVermelha3d, itemFadaVermelha5d, itemFadaVermelha7d:
		return 0
	}
	return efMin
}

// stampTimedItem gives a bare fairy or costume its lifetime. A costume keeps
// the real deadline in ExpiresAt, like the Wanderer Bag, because the legacy
// date arithmetic (BASE_SetItemDate / BASE_CheckItemDate) lands on wrong days.
// A premium mount already has its deadline (perzenExchange) and only gains the
// date the client shows; one without a deadline is left alone.
func stampTimedItem(it *world.Item, now time.Time) {
	bare := it.Effects[0].Effect == 0 && it.Effects[1].Effect == 0 && it.Effects[2].Effect == 0
	if !bare {
		return
	}
	if it.ExpiresAt != 0 {
		if it.Index >= mountTimeFirst && it.Index <= mountTimeLast {
			it.Effects = itemDateEffects(time.Unix(it.ExpiresAt, 0))
		}
		return
	}
	switch {
	case isTimedFairy(it.Index):
		it.Effects = [3]world.Effect{
			{Effect: efWDay, Value: fairyDays(it.Index)}, {Effect: efHour}, {Effect: fairyMinuteEffect(it.Index)},
		}
	case it.Index >= costumeFirst && it.Index <= costumeLast:
		until := now.Add(costumeLifetime)
		it.ExpiresAt = until.Unix()
		it.Effects = itemDateEffects(until)
	}
}

// fairyMinute spends one minute of a stamped fairy, clearing it at zero. The
// legacy BASE_CheckFairyDate never moves past 0 minutes, so its fairies were
// permanent; fixed at the user's request (01/12).
func fairyMinute(it *world.Item) {
	e := &it.Effects
	if !isTimedFairy(it.Index) || e[0].Effect != efWDay || e[1].Effect != efHour ||
		e[2].Effect != efMin && e[2].Effect != 0 {
		return
	}
	left := int(e[0].Value)*24*60 + int(e[1].Value)*60 + int(e[2].Value) - 1
	if left <= 0 {
		*it = world.Item{}
		return
	}
	e[0].Value, e[1].Value, e[2].Value = uint8(left/(24*60)), uint8(left/60%24), uint8(left%60)
	if fairyMinuteEffect(it.Index) == 0 {
		e[2].Effect = 0
	}
}

// timedItemExpired reports whether a costume or premium mount ran out: by its
// deadline, or else by the date printed on it. A mount with neither stays (the
// legacy erased it on sight).
func timedItemExpired(it world.Item, now time.Time) bool {
	mount := it.Index >= mountTimeFirst && it.Index <= mountTimeLast
	costume := it.Index >= costumeFirst && it.Index <= costumeLast
	if !mount && !costume {
		return false
	}
	if it.ExpiresAt != 0 {
		return now.Unix() >= it.ExpiresAt
	}
	e := it.Effects
	if e[0].Effect != efWDay || e[1].Effect != efWMonth || e[2].Effect != efYear {
		return false
	}
	date := time.Date(2000+int(e[2].Value), time.Month(e[1].Value), int(e[0].Value), 0, 0, 0, 0, time.Local)
	return !now.Before(date)
}

// tickTimedEquip is the once-a-minute pass over the worn timed gear.
func (d *Dispatcher) tickTimedEquip(w *world.World, s *world.Session, e *world.Entity, now time.Time) {
	removed := false
	for _, slot := range []int{costumeEquipSlot, fairyEquipSlot, mountEquipSlot} {
		it := &e.Equip[slot]
		before := *it
		switch {
		case timedItemExpired(*it, now):
			*it = world.Item{}
		case slot == fairyEquipSlot && isTimedFairy(it.Index):
			if it.Effects[0].Effect == 0 {
				stampTimedItem(it, now) // worn since before this system
			} else {
				fairyMinute(it)
			}
		case slot == mountEquipSlot:
			stampTimedItem(it, now) // traded before the date was printed on it
		}
		if *it == before {
			continue
		}
		d.sendSlot(w, s, world.ItemPlaceEquip, slot, *it)
		if it.Empty() {
			removed = true
			d.log.Info("etc premium item end", "conn", s.Conn, "item", before.Index)
		}
	}
	if removed {
		d.refreshEquip(w, s, e)
		d.refreshBabyMountSummon(w, s, e)
	}
}
