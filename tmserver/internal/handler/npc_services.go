package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Small service NPCs of _MSG_Quest that were not routed yet. All of them are
// selected by MOB.Merchant (template byte 17), like the legacy npcMerc.
const (
	curandeiroMerchant             = 200 // CURANDEIRO
	godGovernmentMerchant          = 68  // GODGOVERNMENT
	zakumMerchant                  = 30  // ZAKUM ("Leaky_Zakum")
	curandeiroMinX                 = 2116
	godGovernmentKillCost          = 100
	godGovernmentPKGain            = 20
	zakumAreaX1, zakumAreaY1 int16 = 2180, 1160
	zakumAreaX2, zakumAreaY2 int16 = 2296, 1270
)

// Language.txt lines, in the table's Windows-1252 bytes.
const (
	msgOnlyVillage      = "Apenas na cidade."                                 // _NN_OnlyVillage (172)
	msgMoreKillPoint    = "Faltam pontos de PvP (Kills)."                     // _NN_MOREKILLPOINT (499)
	msgZakumQuestEmpty  = "N\xe3o h\xe1 ningu\xe9m atacando o Castelo Zakum." // _NN_Zakum_Quest_empty (223)
	msgZakumQuestByS    = "Agora %s e %d est\xe3o progredindo na quest."      // _SD_Zakum_Quest_by_S_N (222)
	msgCurandeiroNear   = "Aproxime-se"                                       // hard-coded, _MSG_Quest.cpp:2733
	msgCurandeiroHealed = "HP e MP cheios com Sucesso!"                       // hard-coded, _MSG_Quest.cpp:2748
)

func npcMerchantByte(npc *world.Entity) (byte, bool) {
	if npc == nil || len(npc.Template) <= 17 {
		return 0, false
	}
	return npc.Template[17], true
}

func isCurandeiroNPC(npc *world.Entity) bool {
	m, ok := npcMerchantByte(npc)
	return ok && m == curandeiroMerchant
}

func isGodGovernmentNPC(npc *world.Entity) bool {
	m, ok := npcMerchantByte(npc)
	return ok && m == godGovernmentMerchant
}

func isZakumNPC(npc *world.Entity) bool {
	m, ok := npcMerchantByte(npc)
	return ok && m == zakumMerchant
}

// curandeiro ports CURANDEIRO (_MSG_Quest.cpp:2718-2752): a free full HP/MP
// refill, only in Armia. The legacy range test
// `(X < 2116 && X < 2136) || (Y < 2123 && X < 2100)` reduces to X < 2116.
func (d *Dispatcher) curandeiro(w *world.World, s *world.Session, e *world.Entity) {
	if world.Village(e.X, e.Y) != 0 {
		d.sendClientMessage(w, s, msgOnlyVillage)
		return
	}
	if e.X < curandeiroMinX {
		d.sendClientMessage(w, s, msgCurandeiroNear)
		return
	}
	d.refreshScore(e)
	e.HP, e.MP = effectiveMaxHP(e), effectiveMaxMP(e)
	setReqHp(s, e)
	setReqMp(s, e)
	d.sendScore(w, s, e)
	d.sendSetHpMp(w, s, e)
	d.sendClientMessage(w, s, msgCurandeiroHealed)
}

// godGovernment ports GODGOVERNMENT (_MSG_Quest.cpp:2566-2596): 100 kills of the
// current PvP streak buy +20 Chaos Points, capped at 150.
func (d *Dispatcher) godGovernment(w *world.World, s *world.Session, e, npc *world.Entity) {
	if e.CurKill < godGovernmentKillCost {
		d.sendNPCChatText(w, s, npc.ID, msgMoreKillPoint)
		return
	}
	e.PKPoint = uint8(min(int(e.PKPoint)+godGovernmentPKGain, int(pkPointMax)))
	e.CurKill -= godGovernmentKillCost
	d.log.Info("resetpk", "conn", s.Conn, "name", e.Name, "pk", e.PKPoint)
	d.broadcastPKState(w, s, e)
	motion := protocol.EncodeMotion(motionLevelUp, motionLevelUpParm)
	w.Send(s, protocol.MsgMotion, motion)
	w.BroadcastInView(e.ID, protocol.MsgMotion, motion)
}

// zakum ports ZAKUM (_MSG_Quest.cpp:239-252): it reports how many players are in
// the Zakum castle area, naming the last one found (GetUserInArea keeps
// overwriting the name, Server.cpp:4612).
func (d *Dispatcher) zakum(w *world.World, s *world.Session, npc *world.Entity) {
	count, name := 0, ""
	w.ForEachPlaying(-1, func(_ *world.Session, p *world.Entity) {
		if p.X >= zakumAreaX1 && p.X <= zakumAreaX2 && p.Y >= zakumAreaY1 && p.Y <= zakumAreaY2 {
			count++
			name = p.Name
		}
	})
	if count < 1 {
		d.sendNPCChatText(w, s, npc.ID, msgZakumQuestEmpty)
		return
	}
	d.sendNPCChatText(w, s, npc.ID, fmt.Sprintf(msgZakumQuestByS, name, count-1))
}

// MOUNT_MASTER (_MSG_Quest.cpp:171-237): MOB.Merchant 58, "M._de_Montaria".
const (
	mountMasterMerchant = 58
	mountCuredHP        = 20 // stEffect[0].sValue = 20
	mountCuredFeed      = 5  // stEffect[2].cEffect = 5
	mountCureMaxPrice   = 2000000000
)

const (
	msgCureAnimals   = "Se trouxer um animal doente, eu irei cur\xe1-lo." // _NN_Cure_animals (257)
	msgCurePrice     = "Se deseja curar %s, o custo ser\xe1 de %d Gold."  // _DS_S_cure_price_D (258)
	msgCured         = "Montaria foi curada."                             // _NN_Cured (259)
	msgCureFailed    = "Tratamento de montaria falhou."                   // _NN_Cure_failed (260)
	msgNotEnoughGold = "N\xe3o possui gold suficiente."                   // _NN_Not_Enough_Money (113)
)

func isMountMasterNPC(npc *world.Entity) bool {
	m, ok := npcMerchantByte(npc)
	return ok && m == mountMasterMerchant
}

// mountMaster revives a dead growth mount (2330..2389, HP 0) for its catalog
// price. MOUNTLIFE (stEffect[1].cValue) loses rand()%3; if that leaves it at 0
// or below the cure fails and the mount is destroyed, as in the legacy.
func (d *Dispatcher) mountMaster(w *world.World, s *world.Session, e, npc *world.Entity, confirm int) {
	mount := &e.Equip[mountEquipSlot]
	if mount.Index < babyMountLo || mount.Index >= babyMountGrowthHi || mountHP(*mount) > 0 {
		d.sendNPCChatText(w, s, npc.ID, msgCureAnimals)
		return
	}
	price := d.itemPrices[int(mount.Index)]
	if confirm == 0 {
		d.sendNPCChatText(w, s, npc.ID, fmt.Sprintf(msgCurePrice, d.itemNames[int(mount.Index)], price))
		return
	}
	if e.Coin < price {
		d.sendClientMessage(w, s, msgNotEnoughGold)
		return
	}
	if price < 0 || price > mountCureMaxPrice {
		return
	}
	e.Coin -= price

	life := int(mount.Effects[1].Value) - w.Rand().Intn(3)
	if life > 0 {
		d.sendNPCChatText(w, s, npc.ID, msgCured)
		mount.Effects[1].Value = uint8(life)
		mount.Effects[0] = world.Effect{Effect: mountCuredHP, Value: 0} // sValue 20, little-endian
		mount.Effects[2].Effect = mountCuredFeed
	} else {
		d.sendNPCChatText(w, s, npc.ID, msgCureFailed)
		*mount = world.Item{}
	}
	d.log.Info("mount resurrect", "conn", s.Conn, "name", e.Name, "index", mount.Index, "life", life)

	d.refreshScore(e)
	d.sendScore(w, s, e)
	d.sendSlot(w, s, world.ItemPlaceEquip, mountEquipSlot, *mount)
	d.refreshBabyMountSummon(w, s, e) // MountProcess(conn, 0)
	d.sendEtcAndScore(w, s, e)
}

// sendEtcAndScore is sendEtc plus a full score push right behind it. Workaround, cause
// not found: after a mount revive the client's own max HP shows (X<<16 | current HP),
// e.g. "16946 / 84689458"; a fresh UpdateScore rewrites the client's CurrentScore.
func (d *Dispatcher) sendEtcAndScore(w *world.World, s *world.Session, e *world.Entity) {
	d.sendEtc(w, s, e)
	d.sendScoreSelf(w, s, e)
}
