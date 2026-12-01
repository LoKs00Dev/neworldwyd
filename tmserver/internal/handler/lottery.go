package handler

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// lotteryPeriod is "SecCounter % 7400" of the 500 ms timer in 1 s ticks
// (ProcessSecMinTimer.cpp:870).
const lotteryPeriod = 3700

// lotteryMaxPrizes keeps the /gm sorteio status line inside the message panel.
const lotteryMaxPrizes = 10

// lotteryDefaultPrizes is g_pRewardBonus (Basedef.cpp:42). Never mutated.
var lotteryDefaultPrizes = []int16{3210, 3211, 3212}

const lotteryUsage = "/gm sorteio [on|off|premios <id> ...|premios padrao]"

// lotteryState is set by /gm sorteio. The zero value is the boot state: disabled,
// default prizes.
//
// shortcut: memory only, a restart disables the draw and restores the prizes;
// persist it if GMs need the setting to survive restarts.
type lotteryState struct {
	enabled bool
	prizes  []int16 // nil = lotteryDefaultPrizes
}

func (l lotteryState) pool() []int16 {
	if len(l.prizes) == 0 {
		return lotteryDefaultPrizes
	}
	return l.prizes
}

// tickLottery ports the hourly "Sorteio" (ProcessSecMinTimer.cpp:869-911): one
// random online player gets a random prize in the first free cargo slot below
// the last eight, announced to everyone. Full cargo: the draw is lost. Unlike
// the legacy it only runs after a GM enables it.
func (d *Dispatcher) tickLottery(w *world.World) {
	if !d.lottery.enabled || d.tickCount%lotteryPeriod != 0 {
		return
	}
	var online []*world.Session
	w.ForEachPlayer(func(s *world.Session, _ *world.Entity) { online = append(online, s) })
	if len(online) == 0 {
		return
	}
	s := online[w.Rand().Intn(len(online))]
	prizes := d.lottery.pool()
	item := world.Item{Index: prizes[w.Rand().Intn(len(prizes))]}
	cargo := w.Cargo(s.AccountID)
	if cargo == nil {
		return
	}
	for slot := range world.MaxCargo - 8 {
		if !cargo.Items[slot].Empty() {
			continue
		}
		cargo.Items[slot] = item
		d.sendSlot(w, s, world.ItemPlaceCargo, slot, item)
		name := w.Entity(s.Conn).Name
		payload := protocol.EncodeMagicTrumpetBody(fmt.Sprintf("Personagem [%s] foi sorteado e ganhou {%s}.", name, d.itemNames[int(item.Index)]))
		w.ForEachPlaying(-1, func(vs *world.Session, _ *world.Entity) {
			w.SendTo(vs, protocol.Header{Type: protocol.MsgMagicTrumpet, ID: 0}, payload)
		})
		w.SaveCargoThen(s, func(*world.World, *world.Session) {})
		d.log.Info("lottery", "conn", s.Conn, "name", name, "item", item.Index, "slot", slot)
		return
	}
	d.log.Info("lottery lost: cargo full", "conn", s.Conn, "item", item.Index)
}

// gmLottery handles "/gm sorteio": switches the draw on or off and replaces its
// prize list. Every accepted command answers with the resulting state.
func (d *Dispatcher) gmLottery(w *world.World, s *world.Session, rest string) {
	fields := strings.Fields(strings.ToLower(rest))
	switch {
	case len(fields) == 0:
	case len(fields) == 1 && fields[0] == "on":
		d.lottery.enabled = true
	case len(fields) == 1 && fields[0] == "off":
		d.lottery.enabled = false
	case len(fields) == 2 && fields[0] == "premios" && fields[1] == "padrao":
		d.lottery.prizes = nil
	case len(fields) > 1 && len(fields) <= lotteryMaxPrizes+1 && fields[0] == "premios":
		prizes := make([]int16, 0, len(fields)-1)
		for _, f := range fields[1:] {
			id, err := strconv.Atoi(f)
			// An empty catalog (no -content) cannot tell known items apart.
			if err != nil || id <= 0 || id >= world.MaxItem || (len(d.itemNames) > 0 && d.itemNames[id] == "") {
				d.sendClientMessage(w, s, "Item inv\xe1lido: "+f)
				return
			}
			prizes = append(prizes, int16(id))
		}
		d.lottery.prizes = prizes
	default:
		d.sendClientMessage(w, s, lotteryUsage)
		return
	}
	state := "desligado"
	if d.lottery.enabled {
		state = "ligado"
	}
	d.sendClientMessage(w, s, fmt.Sprintf("Sorteio %s. Pr\xeamios: %s", state, strings.Trim(fmt.Sprint(d.lottery.pool()), "[]")))
}
