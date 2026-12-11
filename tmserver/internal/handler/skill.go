package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// eighthSkillCoin is the gold price of the exclusive 8th skill of a tree
// (_MSG_ApplyBonus.cpp: 50M regardless of tier).
const eighthSkillCoin = 50_000_000

// ApplyBonus refusals (Language.txt 106/110/111), Windows-1252 bytes.
const (
	msgMaxPoint200        = "N\xe3o pode passar do n\xedvel 200."                   // _NN_Maximum_Point_200_Now
	msgNeedLevelToLearn   = "N\xe3o possui n\xedvel para aprender essa habilidade." // _NN_Need_More_Level_To_Learn
	msgNeedMasteryToLearn = "N\xe3o possui aprendizado para obter essa habilidade." // _NN_Need_More_Mastery_To_Learn
)

// deriveSkillBonus recomputes the free skill points from level and the learned
// mask — SkillBonus is DERIVED, not persisted (BASE_GetBonusSkillPoint,
// Basedef.cpp:850, called on character load): level*3 (+1/level past 199,
// +9 once the Pílula do Poder Mágico was taken — QuestInfo.Mortal.PilulaOrc,
// Basedef.cpp:865-868, issue #404) minus the SkillPoint cost of every learned
// class skill (bits 0-23; the Sephira bits 24-31 are book-taught and cost
// nothing). Tier adders (Basedef.cpp:854-858): Arch +112, every Celestial tier
// +1500 — without them a fresh Celestial (level 0) had no skill points.
// A negative rest clamps to 0 (the legacy would wrap an unsigned field).
func (d *Dispatcher) deriveSkillBonus(e *world.Entity) {
	if d.spells == nil {
		e.SkillBonus = 0
		return
	}
	per := int(e.Level) * 3
	switch {
	case e.ClassMaster == classMasterArch:
		per += 112
	case isCelestialTier(e.ClassMaster):
		per += 1500
	}
	if mod := int(e.Level) - 199; mod > 0 {
		per += mod
	}
	if e.PilulaOrc != 0 {
		per += pilulaOrcSkillBonus
	}
	spent := 0
	for j := 0; j < content.MaxSkill; j++ {
		if e.LearnedSkill&(1<<j) == 0 {
			continue
		}
		if sp, ok := d.spells.Get(int(e.Class)*content.MaxSkill + j); ok {
			spent += sp.SkillPoint
		}
	}
	rest := per - spent
	if rest < 0 {
		rest = 0
	}
	e.SkillBonus = uint16(rest)
}

// learnSkill is ApplyBonus BonusType==2 (_MSG_ApplyBonus.cpp:131-249): learn the
// skill g_pItemList index Detail (5000+idx) from a class-master NPC (TargetID).
// Runs in the loop goroutine.
func (d *Dispatcher) learnSkill(w *world.World, s *world.Session, e *world.Entity, detail int, targetID int) {
	if d.spells == nil || detail < 5000 || detail > 5095 {
		return
	}
	if targetID < world.MaxUser || targetID >= world.MaxMob {
		return // learn requests must come through an NPC
	}
	skillclass := (detail - 5000) / content.MaxSkill
	skillpos := (detail - 5000) % content.MaxSkill
	if int(e.Class) != skillclass {
		d.notify(w, s, NoticeOtherClassSkill)
		return
	}
	sp, ok := d.spells.Get(skillpos + content.MaxSkill*skillclass)
	if !ok {
		return
	}
	if sp.SkillPoint > int(e.SkillBonus) {
		d.notify(w, s, NoticeNotEnoughSkillPoint)
		return
	}
	isEighth := skillpos == 7 || skillpos == 15 || skillpos == 23
	if isEighth {
		// The 8th skill of each tree is exclusive: only one of the three, only
		// after the tree's 7 previous skills, and it costs 50M gold on top.
		if e.LearnedSkill&(1<<7|1<<15|1<<23) != 0 {
			d.notify(w, s, NoticeOnlyOneEighthSkill)
			return
		}
		learned := 0
		for i := 1; i <= 7; i++ {
			if e.LearnedSkill&(1<<(skillpos-i)) != 0 {
				learned++
			}
		}
		if learned != 7 {
			d.notify(w, s, NoticeLearnPrereq)
			return
		}
		if e.Coin < eighthSkillCoin {
			d.notify(w, s, NoticeNotEnoughCoin)
			return
		}
	}
	if e.LearnedSkill&(1<<skillpos) != 0 {
		d.notify(w, s, NoticeAlreadyLearned)
		return
	}
	// Learn requirements live in g_pItemList[5000+idx] (all zero in this fork's
	// ItemList.csv, but the gate is kept): level, and per-tree mastery vs the
	// live Special[1..3].
	if req, ok := d.itemReqs[detail]; ok {
		// User rule (29/11): Celestial and Sub-Celestial tiers ignore the level
		// requirement (they restart at level 0); mastery requirements still apply.
		if !isCelestialTier(e.ClassMaster) && e.Level < int32(req.Lvl) {
			d.sendClientMessage(w, s, msgNeedLevelToLearn) // _MSG_ApplyBonus.cpp:221
			return
		}
		if e.Special[1] < req.Int || e.Special[2] < req.Dex || e.Special[3] < req.Con {
			d.sendClientMessage(w, s, msgNeedMasteryToLearn) // _MSG_ApplyBonus.cpp:215
			return
		}
	}
	if isEighth {
		e.Coin -= eighthSkillCoin
	}
	e.LearnedSkill |= 1 << skillpos
	e.SkillBonus -= uint16(sp.SkillPoint)
	d.refreshScore(e)
	d.sendScore(w, s, e)
	d.sendEtc(w, s, e)
	d.log.Info("skill learned", "conn", s.Conn, "skill", skillpos+content.MaxSkill*skillclass,
		"name", sp.Name, "cost", sp.SkillPoint, "rest", e.SkillBonus)
}

// applySpecialBonus is ApplyBonus BonusType==1 (_MSG_ApplyBonus.cpp:85-129):
// allocate one mastery point into BaseSpecial[detail]. The per-point caps: half
// of 3*(level+1), and an absolute 200 — raised to 255 for the tree whose 8th
// skill is learned (bits 7/15/23 ↔ Detail 1/2/3).
func (d *Dispatcher) applySpecialBonus(w *world.World, s *world.Session, e *world.Entity, detail int) {
	if e.SpecialBonus == 0 {
		d.sendEtc(w, s, e)
		return
	}
	if detail < 0 || detail > 3 {
		return
	}
	maxSpecialLevel := 3 * (int(e.Level) + 1)
	maxSpecial := int16(200)
	if (detail == 1 && e.LearnedSkill&(1<<7) != 0) ||
		(detail == 2 && e.LearnedSkill&(1<<15) != 0) ||
		(detail == 3 && e.LearnedSkill&(1<<23) != 0) {
		maxSpecial = 255
	}
	// Celestial tiers add 3*400 (_MSG_ApplyBonus.cpp:97-98); without it a level-0
	// Celestial was capped at 1 point per tree.
	if isCelestialTier(e.ClassMaster) {
		maxSpecialLevel += 3 * 400
	}
	if int(e.BaseSpecial[detail]) >= maxSpecialLevel>>1 {
		d.notify(w, s, NoticeMaxPoint)
		return
	}
	if e.BaseSpecial[detail] >= maxSpecial {
		d.sendClientMessage(w, s, msgMaxPoint200) // _MSG_ApplyBonus.cpp:116
		return
	}
	e.SpecialBonus--
	e.BaseSpecial[detail]++
	d.refreshScore(e)
	d.sendScore(w, s, e)
	d.sendEtc(w, s, e)
}

// dropForgottenSkills empties the hotbar slots holding a class skill the character
// no longer knows and pushes the new bar. The legacy leaves them there, and the
// client's magic macro then stalls on the unlearned buff and casts nothing.
func (d *Dispatcher) dropForgottenSkills(w *world.World, s *world.Session, e *world.Entity) {
	changed := false
	drop := func(bar []uint8) {
		for i, v := range bar {
			// Slots hold class-relative indices; 96+ (Sephira) and 255 (empty) stay.
			if int(v) < content.MaxSkill && e.LearnedSkill&(1<<v) == 0 {
				bar[i], changed = 255, true
			}
		}
	}
	drop(e.SkillBar[:])
	drop(s.ShortSkill[:])
	if changed {
		w.SendTo(s, protocol.Header{Type: protocol.MsgSetShortSkill, ID: protocol.IDScene},
			protocol.EncodeSetShortSkill(e.SkillBar, s.ShortSkill))
	}
}

// setShortSkill handles _MSG_SetShortSkill (0x0378, 32-byte body): the client
// pushes its hotbar layout — Skill1[4] → MOB.SkillBar (persisted with the
// character), Skill2[16] → CUser.CharShortSkill (echoed back at login in the
// CNFCharacterLogin tail). No response (_MSG_SetShortSkill.cpp).
func (d *Dispatcher) setShortSkill(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	e := w.Entity(s.Conn)
	if e == nil || s.Mode != world.UserPlay {
		return
	}
	if len(payload) < 20 {
		return
	}
	copy(e.SkillBar[:], payload[0:4])
	copy(s.ShortSkill[:], payload[4:20])
}
