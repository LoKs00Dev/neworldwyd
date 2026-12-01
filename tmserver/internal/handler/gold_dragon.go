package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// GOLD_DRAGON (_MSG_Quest.cpp:1471-1625): MOB.Merchant 4 ("Dragao_Dourado",
// "Gold_Dragon", and every other template whose byte 17 is 4 — the legacy routes
// on that byte alone). In order it tries the Treasure Map combine
// (CombineTreasureMap, Server.cpp:9337), the g_pTreasure exchange, and the
// seven-crystal weapon enchant.
//
// The g_pTreasure exchange (:1479-1543) is not ported: the table comes from the
// "Treasure Settings" block of gameconfig.txt, whose eight rows ship all zero
// (Source 0 is skipped), so in this content the loop never matches. It is only
// fillable at runtime through the +trsource/+trtarget/+trrate admin commands.
const (
	goldDragonMerchant = 4

	treasureMapFirst = 788 // Mapa_do_Continente_1..6 = 788..793
	treasureMapLast  = 793
	treasureChestVII = 485 // Baú_do_Tesouro_VII: what a stray map piece becomes

	crystalFirst = 421 // Cristal_I..VII = 421..427
	crystalCount = 7

	goldDragonAffect     = 44 // SetAffect(conn, 44, 200, 200)
	goldDragonAffectTime = 200

	goldDragonEmotionRobe  = 23
	goldDragonEmotionArmor = 15
)

// treasureMapOffsets are the carry offsets of pieces 788..793 relative to the
// 788: a 2x3 block in the 9-wide inventory grid (Server.cpp:9341-9369).
var treasureMapOffsets = [6]int{0, 1, 9, 10, 18, 19}

const (
	msgTreasureMapDone   = "Mapa do tesouro est\xe1 conclu\xeddo."                    // _NN_Treasure_Map (267)
	msgCongratulations   = "Parab\xe9ns!"                                             // _NN_Congratulations (201)
	msgEquipWeaponToEnch = "Traga uma arma para ser aben\xe7oada."                    // _NN_Equip_Weapon_To_Enchant (63)
	msgOnlyNormalWeapons = "Somente armas comuns podem ser aben\xe7oadas."            // _NN_Only_Nomal_Weapons (64)
	msgIWillEnchant      = "Aprimorarei sua arma %s."                                 // _SN_I_Wwill_Enchant_Your_Weapon (61)
	msgNowIWillEnchant   = "Seu equipamento %s ser\xe1 aprimorado com os 7 cristais." // _SN_Now_I_Will_Enchant_Your (65)
	msgGather7Crystals   = "Consiga 7 cristais, da\xed fale comigo."                  // _NN_Gather_7_Clistals (62)
)

func isGoldDragonNPC(npc *world.Entity) bool {
	m, ok := npcMerchantByte(npc)
	return ok && m == goldDragonMerchant
}

// goldDragon ports the GOLD_DRAGON case. The legacy never checks confirm.
func (d *Dispatcher) goldDragon(w *world.World, s *world.Session, e, npc *world.Entity) {
	if d.combineTreasureMap(w, s, e) {
		return
	}
	d.goldDragonEnchant(w, s, e, npc)
}

// combineTreasureMap is CombineTreasureMap (Server.cpp:9337-9440). It scans all
// MAX_CARRY slots, not the player's active limit. A complete map laid out as the
// 2x3 block is consumed (the legacy only notifies the DBServer with an
// "ETC treasure_map" record, which nothing acts on); otherwise every loose piece
// turns into a Baú do Tesouro VII. It reports whether the NPC is done.
func (d *Dispatcher) combineTreasureMap(w *world.World, s *world.Session, e *world.Entity) bool {
	for i := range e.Carry {
		if !treasureMapAt(e, i) {
			continue
		}
		d.log.Info("etc treasure_map", "conn", s.Conn, "account", s.AccountName, "name", e.Name)
		for _, off := range treasureMapOffsets {
			// The legacy zeroes only sIndex, leaving the effects in place.
			e.Carry[i+off].Index = 0
			d.sendSlot(w, s, world.ItemPlaceCarry, i+off, e.Carry[i+off])
		}
		d.sendClientMessage(w, s, msgTreasureMapDone)
		w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
		return true
	}
	n := 0
	for i := range e.Carry {
		if idx := e.Carry[i].Index; idx >= treasureMapFirst && idx <= treasureMapLast {
			e.Carry[i].Index = treasureChestVII // effects kept, as in the legacy
			d.sendSlot(w, s, world.ItemPlaceCarry, i, e.Carry[i])
			n++
		}
	}
	if n == 0 {
		return false
	}
	d.sendClientMessage(w, s, msgCongratulations)
	w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
	return true
}

// treasureMapAt reports whether pieces 788..793 sit at slot i's 2x3 block.
func treasureMapAt(e *world.Entity, i int) bool {
	for k, off := range treasureMapOffsets {
		if i+off >= len(e.Carry) || int(e.Carry[i+off].Index) != treasureMapFirst+k {
			return false
		}
	}
	return true
}

// goldDragonEnchant is the crystal branch (_MSG_Quest.cpp:1545-1624): one of
// each Cristal I..VII re-rolls a plain (+0) weapon's three effects with
// SetItemBonus(weapon, 25*7/10 + ReqLvl, 1, DropBonus).
func (d *Dispatcher) goldDragonEnchant(w *world.World, s *world.Session, e, npc *world.Entity) {
	var crystals [crystalCount]int
	for i := range crystals {
		crystals[i] = -1
	}
	found := 0
	limit := activeCarryLimit(e)
	for i := 0; i < limit; i++ {
		if x := int(e.Carry[i].Index) - crystalFirst; x >= 0 && x < crystalCount && crystals[x] == -1 {
			crystals[x] = i
			found++
		}
	}
	if found != crystalCount {
		d.sendNPCChatText(w, s, npc.ID, msgGather7Crystals)
		return
	}
	weapon := &e.Equip[newbieWeaponSlot]
	if weapon.Index == 0 {
		d.sendNPCChatText(w, s, npc.ID, msgEquipWeaponToEnch)
		return
	}
	if itemSanc(*weapon) > 0 {
		d.sendNPCChatText(w, s, npc.ID, msgOnlyNormalWeapons)
		return
	}
	// SendEmotion(conn, 23, 0) for a robe user (Equip[0]/10 == 0), else 15.
	emotion := goldDragonEmotionArmor
	if e.Equip[0].Index/10 == 0 {
		emotion = goldDragonEmotionRobe
	}
	d.sendRefineMotion(w, s, e.ID, emotion, 0)
	before := weapon.Effects
	weapon.Effects = [3]world.Effect{}
	info := d.bonusItem(weapon.Index)
	refine.ItemBonus(weapon, 25*crystalCount/10+info.ReqLvl, true, int(e.EquipDropBonus), info, w.Rand().Rand)
	for _, slot := range crystals {
		e.Carry[slot] = world.Item{}
	}
	d.sendCarry(w, s, e)
	// Parity: the legacy sends this format string raw, "%s" and all.
	d.sendClientMessage(w, s, msgIWillEnchant)
	d.sendSlot(w, s, world.ItemPlaceEquip, newbieWeaponSlot, *weapon)
	d.sendNPCChatText(w, s, npc.ID, fmt.Sprintf(msgNowIWillEnchant, e.Name))
	d.questAffect(e, goldDragonAffect, goldDragonAffectTime, goldDragonAffectTime)
	d.refreshScore(e)
	d.sendScore(w, s, e)
	d.sendAffect(w, s, e)
	w.SaveCharacterThen(s, func(*world.World, *world.Session) {})
	d.log.Info("etc crystal", "conn", s.Conn, "name", e.Name, "count", found,
		"weapon", weapon.Index, "from", before, "to", weapon.Effects)
}
