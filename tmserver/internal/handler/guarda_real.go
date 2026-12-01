package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// GUARDA_REAL_EVT1 (_MSG_Quest.cpp:2664-2713): Merchant 100 / EF_GRADE0 30, the
// event Guarda Real (issue #323). It swaps one Bolsa da Sorte for a Baú de
// Runas whose EF 61 value is the rune tier. The shipped NPC is "Guarda_da_Sorte"
// (NPCGener #6084, Armia 2098,2101).
const (
	guardaRealGrade     = 30
	itemBolsaDaSorte    = 4104
	itemBauDeRunas      = 4007
	guardaRealRuneEf    = 61
	guardaRealRollRange = 100
)

const msgItemArrived = "!Chegou o item %s" // _SN_Item_Arrived (478)

func isGuardaRealNPC(npc *world.Entity) bool {
	return npc != nil && npc.Merchant == 100 && npc.Grade == guardaRealGrade
}

// guardaReal ports the case. The legacy never checks confirm.
func (d *Dispatcher) guardaReal(w *world.World, s *world.Session, e, npc *world.Entity) {
	limit := activeCarryLimit(e)
	slot := -1
	for i := 0; i < limit; i++ {
		if e.Carry[i].Index == itemBolsaDaSorte {
			slot = i
			break
		}
	}
	if slot < 0 {
		d.sendNPCChatText(w, s, npc.ID, fmt.Sprintf(msgRuneQuestBring, d.itemNames[itemBolsaDaSorte]))
		return
	}
	e.Carry[slot] = world.Item{} // BASE_ClearItem
	d.sendSlot(w, s, world.ItemPlaceCarry, slot, e.Carry[slot])

	// Parity: the legacy tests _rd < 66, then _rd < 33 (unreachable), then
	// falls to 3, so the tier is 1 (66%) or 3 (34%) and never 2.
	tier := uint8(3)
	if w.Rand().Intn(guardaRealRollRange) < 66 {
		tier = 1
	}
	reward := world.Item{Index: itemBauDeRunas, Effects: [3]world.Effect{{Effect: guardaRealRuneEf, Value: tier}}}
	d.newbiePutItem(w, s, e, reward) // PutItem
	d.sendClientMessage(w, s, fmt.Sprintf(msgItemArrived, d.itemNames[itemBauDeRunas]))
	w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
	d.log.Info("guarda real evt1", "conn", s.Conn, "name", e.Name, "tier", tier)
}
