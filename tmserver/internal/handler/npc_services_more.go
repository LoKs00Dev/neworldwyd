package handler

import (
	"fmt"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/level"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// ARZAN_DRAGON (_MSG_Quest.cpp:1398-1470): MOB.Merchant 62, "Dragao_de_Azran".
const (
	arzanDragonMerchant = 62
	arzanDragonCost     = 2000000
	arzanMaterialFirst  = 1721 // materials are 1721..1725
	griupanItem         = 1726
)

// arzanMaterialNeed is how many of each material 1721..1725 the Griupan takes.
var arzanMaterialNeed = [5]int{10, 2, 4, 1, 1}

const (
	msgSnowimpNeedGold = "Requer 2000000 Gold para produzir um Griupan." // _NN_snowimp_need_2MGold (293)
	msgNeedFiveMats    = "Voc\xea deve coletar cinco materiais."         // _NN_Need_5_materials (291)
	msgSnowimpCreated  = "Obteve sucesso na produ\xe7\xe3o de Griupan."  // _NN_snowimp_create_success (292)
)

func isArzanDragonNPC(npc *world.Entity) bool {
	m, ok := npcMerchantByte(npc)
	return ok && m == arzanDragonMerchant
}

// arzanDragon crafts the Griupan. The legacy never checks confirm.
func (d *Dispatcher) arzanDragon(w *world.World, s *world.Session, e, npc *world.Entity) {
	if e.Coin < arzanDragonCost {
		d.sendNPCChatText(w, s, npc.ID, msgSnowimpNeedGold)
		return
	}
	limit := activeCarryLimit(e)
	var have [5]int
	for i := 0; i < limit; i++ {
		if x := int(e.Carry[i].Index) - arzanMaterialFirst; x >= 0 && x < len(have) {
			have[x]++
		}
	}
	for x, need := range arzanMaterialNeed {
		if have[x] < need {
			d.sendNPCChatText(w, s, npc.ID, msgNeedFiveMats)
			return
		}
	}
	for x, need := range arzanMaterialNeed {
		for i := 0; i < limit && need > 0; i++ {
			if int(e.Carry[i].Index) == arzanMaterialFirst+x {
				e.Carry[i] = world.Item{}
				d.sendSlot(w, s, world.ItemPlaceCarry, i, e.Carry[i])
				need--
			}
		}
	}
	e.Coin -= arzanDragonCost
	d.sendEtc(w, s, e)
	griupan := world.Item{Index: griupanItem, Effects: [3]world.Effect{{Effect: efSanc, Value: uint8(w.Rand().Intn(4))}}}
	d.newbiePutItem(w, s, e, griupan) // PutItem
	d.sendClientMessage(w, s, msgSnowimpCreated)
	w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
	d.log.Info("arzan_dragon snowimp create", "conn", s.Conn, "name", e.Name, "level", e.Level)
}

// KINGDOM (_MSG_Quest.cpp:1128-1246): MOB.Merchant 26, "Kingdom_Broker". For 16
// sapphires a kingdom member trades the kingdom cape for the neutral one.
const (
	kingdomBrokerMerchant = 26
	kingdomLeaveCost      = 16
)

const (
	msgNotOnWeekend   = "N\xe3o \xe9 possivel utilizar domingo."                      // _NN_NotEquip_Saturday (390)
	msgLeavingKingdom = "Voc\xea ser\xe1 removido deste reino se trouxer 16 safiras." // _NN_Leaving_kingdom (199)
	msgNeedSapphires  = "Voc\xea precisa de %d safira(as)."                           // _DN_Need_D_Sapphire (177)
)

// neutralCape maps each kingdom cape to its neutral twin (_MSG_Quest.cpp:1200-1213).
var neutralCape = map[int16]int16{
	543: 549, 544: 549,
	545: 548, 546: 548,
	3191: 3193, 3192: 3193,
	3194: 3196, 3195: 3196,
	3197: 3199, 3198: 3199,
}

func isKingdomBrokerNPC(npc *world.Entity) bool {
	m, ok := npcMerchantByte(npc)
	return ok && m == kingdomBrokerMerchant
}

func (d *Dispatcher) kingdomBroker(w *world.World, s *world.Session, e *world.Entity, confirm int) {
	if wd := d.now().In(time.Local).Weekday(); wd == time.Saturday || wd == time.Sunday {
		d.sendClientMessage(w, s, msgNotOnWeekend)
		return
	}
	if e.Clan != clanHekalotia && e.Clan != clanAkelonia {
		// The legacy tests Clan == 7 inside a Clan != 7 && != 8 branch, so it
		// always answers Bless2 here.
		d.sendClientMessage(w, s, msgKingBless2)
		return
	}
	if confirm == 0 {
		d.sendClientMessage(w, s, msgLeavingKingdom)
		return
	}
	if sapphireValue(e) < kingdomLeaveCost {
		d.sendClientMessage(w, s, fmt.Sprintf(msgNeedSapphires, kingdomLeaveCost))
		return
	}
	for _, slot := range paySapphires(e, kingdomLeaveCost) {
		d.sendSlot(w, s, world.ItemPlaceCarry, slot, e.Carry[slot])
	}
	if to, ok := neutralCape[e.Equip[capeEquipSlot].Index]; ok {
		e.Equip[capeEquipSlot].Index = to
	}
	if e.Clan == clanHekalotia {
		d.sendClientMessage(w, s, msgKingBless1)
	} else {
		d.sendClientMessage(w, s, msgKingBless2)
	}
	d.sendSlot(w, s, world.ItemPlaceEquip, capeEquipSlot, e.Equip[capeEquipSlot])
	// GetCurrentScore zeroes a player's Clan and re-derives it from the cape
	// (CMob.cpp:635, Basedef.cpp:3222-3247): a neutral cape leaves it at 0.
	e.Clan = kingClanFromCape(0, e.Equip[capeEquipSlot].Index)
	d.refreshScore(e)
	clan := protocol.EncodeStandardParm(int32(e.Clan))
	h := protocol.Header{Type: protocol.MsgSetClan, ID: uint16(s.Conn)}
	w.SendTo(s, h, clan)
	w.ForEachInView(s.Conn, func(vs *world.Session, _ *world.Entity) { w.SendTo(vs, h, clan) })
	d.refreshEquip(w, s, e) // SendEquip
	w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
	d.log.Info("remove mantle", "conn", s.Conn, "name", e.Name)
}

// MESTREHAB (_MSG_Quest.cpp:1746-1894): MOB.Merchant 31, "Mestre_Haby".
const (
	mestreHabyMerchant = 31
	mestreHabyTicket   = 3336 // replaces the sapphire price
	// defaultStatSapphire is gameconfig.txt "statsapphire"; /gm +statsapphire.
	defaultStatSapphire = 30
	statResetPerAttr    = 100
	mestreHabyAffect    = 44 // SetAffect(conn, 44, 20, 20)
	mestreHabyAffectTL  = 20
)

const (
	msgWantStatInit   = "100 pontos de atributos ser\xe3o redistribu\xeddos se trouxer %d safiras." // _DN_Want_Stat_Init (203)
	msgCantWithArmor  = "No momento voc\xea n\xe3o pode equipar arma e armadura."                   // _NN_Cant_with_armor (205)
	msgNeedSapphires2 = "Voc\xea precisa de %d safiras."                                            // _DN_Need_D_Sapphire2 (189)
	msgStatInit       = "Pontos de atributos foram redistribu\xeddos."                              // _NN_Stat_Initialized (202)
)

func isMestreHabyNPC(npc *world.Entity) bool {
	m, ok := npcMerchantByte(npc)
	return ok && m == mestreHabyMerchant
}

// mestreHaby returns up to 100 allocated points of each attribute, for 30
// sapphires or one 3336, with Equip[1..7] empty.
func (d *Dispatcher) mestreHaby(w *world.World, s *world.Session, e, npc *world.Entity, confirm int) {
	if confirm == 0 {
		d.sendNPCChatText(w, s, npc.ID, fmt.Sprintf(msgWantStatInit, d.statSapphire))
		return
	}
	for i := 1; i < 8; i++ {
		if !e.Equip[i].Empty() {
			d.sendNPCChatText(w, s, npc.ID, msgCantWithArmor)
			return
		}
	}
	limit := activeCarryLimit(e)
	ticket := -1
	for i := 0; i < limit; i++ {
		if e.Carry[i].Index == mestreHabyTicket {
			ticket = i
			break
		}
	}
	if ticket < 0 && sapphireValue(e) < d.statSapphire {
		d.sendNPCChatText(w, s, npc.ID, fmt.Sprintf(msgNeedSapphires2, d.statSapphire))
		return
	}
	if ticket >= 0 {
		e.Carry[ticket] = world.Item{}
		d.sendSlot(w, s, world.ItemPlaceCarry, ticket, e.Carry[ticket])
	} else {
		for _, slot := range payStatSapphires(e, d.statSapphire) {
			d.sendSlot(w, s, world.ItemPlaceCarry, slot, e.Carry[slot])
		}
	}

	base := level.BaseStats(e.Class)
	for i, attr := range []*int16{&e.BaseStr, &e.BaseInt, &e.BaseDex, &e.BaseCon} {
		spent := int32(*attr) - base[i]
		*attr -= int16(min(max(spent, 0), statResetPerAttr))
	}
	d.log.Info("mestre_hab resetscore 100", "conn", s.Conn, "name", e.Name)
	e.ScoreBonus = scoreBonusFor(e)        // BASE_GetBonusScorePoint
	e.BaseMaxHP, e.BaseMaxMP = baseHpMp(e) // BASE_GetHpMp
	d.questAffect(e, mestreHabyAffect, mestreHabyAffectTL, mestreHabyAffectTL)
	d.refreshScore(e)
	d.sendScore(w, s, e)
	d.sendAffect(w, s, e)
	d.sendEtc(w, s, e)
	d.sendClientMessage(w, s, msgStatInit)
	w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
}

// payStatSapphires is the Mestre Haby's own payment loop (_MSG_Quest.cpp:1808-1828):
// unlike paySapphires, a 4131 is only taken while at least 10 are still due.
func payStatSapphires(e *world.Entity, cost int) []int {
	var changed []int
	for i := 0; i < activeCarryLimit(e) && cost > 0; i++ {
		switch {
		case e.Carry[i].Index == sapphireUnit1:
			cost--
		case e.Carry[i].Index == sapphireUnit10 && cost >= 10:
			cost -= 10
		default:
			continue
		}
		e.Carry[i] = world.Item{}
		changed = append(changed, i)
	}
	return changed
}

// baseHpMp is BASE_GetHpMp (Basedef.cpp:1214-1248): class base + 2 per Con/Int
// above the class base + IncHP/IncMP per level (MAX_LEVEL added for the
// celestial tiers), capped at MAX_HP/MAX_MP.
func baseHpMp(e *world.Entity) (int32, int32) {
	if isCelestialTier(e.ClassMaster) {
		return celestialBaseHpMp(e.Class, e.BaseCon, e.BaseInt, e.Level)
	}
	base := level.BaseStats(e.Class)
	hp := base[4] + (int32(e.BaseCon)-base[3])*2 + e.Level*level.IncHP(e.Class)
	mp := base[5] + (int32(e.BaseInt)-base[1])*2 + e.Level*level.IncMP(e.Class)
	return min(hp, level.MaxHPCap), min(mp, level.MaxMPCap)
}
