package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// CARBUNCLE_WIND (_MSG_Quest.cpp:2365-2394): MOB.Merchant 120. The shipped
// templates on it are the three training-grounds "Ajudante" NPCs (NPCGener
// 3812-3814); the Carbuncle_Wind template itself is never spawned.
const (
	carbuncleWindMerchant = 120
	carbuncleMaxLevel     = 100 // CurrentScore.Level >= 100 is refused

	// SetAffect(conn, skill, 400, 100) — 400 is the time percentage, 100 the level.
	carbuncleAffectTime  = 400
	carbuncleAffectLevel = 100

	// Server rule, not legacy: the Ajudante buffs last 120 seconds, whatever the
	// general cast-affect duration policy says.
	carbuncleBuffSeconds = 120

	// mobSkillBarOffset is STRUCT_MOB.SkillBar[4] in the 816-byte template.
	mobSkillBarOffset = 796
	skillBarEmpty     = 255
)

// carbuncleSkills pairs each SkillBar slot with the buff it gates
// (_MSG_Quest.cpp:2379-2386). The slot's value is only a gate: any byte other
// than 255 grants the fixed skill, so the Ajudantes' [41 0 0 0] give all four.
var carbuncleSkills = [4]int{41, 43, 44, 45}

// msgCarbuncle is _SN_CARBUNCLEMSG (534), Windows-1252.
const msgCarbuncle = "Sente-se mais forte agora %s?"

func isCarbuncleWindNPC(npc *world.Entity) bool {
	return npc != nil && len(npc.Template) > 17 && npc.Template[17] == carbuncleWindMerchant
}

// carbuncleWind buffs a Mortal/Arch below level 100. Like the legacy case it
// ignores confirm and does not charge anything.
func (d *Dispatcher) carbuncleWind(w *world.World, s *world.Session, e, npc *world.Entity) {
	if (e.ClassMaster != classMasterMortal && e.ClassMaster != classMasterArch) || e.Level >= carbuncleMaxLevel {
		d.sendNPCChatText(w, s, npc.ID, msgLevelLimit2)
		return
	}
	ticks := AffectTicksFromSeconds(carbuncleBuffSeconds)
	dur := world.AffectDuration{MinTicks: ticks, MaxTicks: ticks}
	for slot, skill := range carbuncleSkills {
		if npcSkillBar(npc, slot) != skillBarEmpty {
			d.questAffectFor(e, skill, carbuncleAffectTime, carbuncleAffectLevel, dur)
		}
	}
	d.refreshScore(e)
	d.sendScore(w, s, e)
	d.sendAffect(w, s, e)
	d.sendNPCChatText(w, s, npc.ID, fmt.Sprintf(msgCarbuncle, e.Name))
	d.log.Info("carbuncle buff", "conn", s.Conn, "name", e.Name, "npc", npc.ID)
}

// npcSkillBar reads MOB.SkillBar[slot] from the NPC template; a short template
// reads as empty.
func npcSkillBar(npc *world.Entity, slot int) byte {
	i := mobSkillBarOffset + slot
	if i >= len(npc.Template) {
		return skillBarEmpty
	}
	return npc.Template[i]
}
