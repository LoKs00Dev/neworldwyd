package handler

import (
	"context"
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/level"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

const archCrystalFirstItem = 4106

// useArchCrystal restores Vol 187 with the intended Arch/356+ prerequisites.
// The local C++ comments those checks out; issue #327 deliberately restores them.
func (d *Dispatcher) useArchCrystal(w *world.World, s *world.Session, e *world.Entity, src int) {
	// Legacy refusals are SendClientMessage panels, then SendItem (_MSG_UseItem.cpp:3366-3404).
	reject := func(message string) {
		d.sendClientMessage(w, s, message)
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	}
	if e.ClassMaster != classMasterArch {
		reject("Quest permitida somente \xe0 Archs.") // :3368-3372 (commented out in the C++)
		return
	}
	if e.Level < 355 {
		reject(fmt.Sprintf(dnLevelLimitFm, 356)) // :3375-3380 (commented out in the C++)
		return
	}
	idx := e.Carry[src].Index
	stage := int(idx) - archCrystalFirstItem + 1
	if stage <= int(e.ArchCrystalStage) {
		reject(msgYouveDoneAlready) // :3385-3397
		return
	}
	if stage != int(e.ArchCrystalStage)+1 || stage > 4 {
		reject(nnNeedBeforeQuest) // :3399-3404
		return
	}
	staged := *e
	staged.ArchCrystalStage = uint8(stage)
	// Issue #348 restores deleveling, which the local legacy source comments
	// out. A crystal must never level up an inconsistent/administrative save.
	staged.Exp = max(staged.Exp-100_000_000, 0)
	staged.Level = min(staged.Level, level.ForExpTier(staged.Exp, staged.ClassMaster))
	if lost := e.Level - staged.Level; lost > 0 {
		staged.BaseMaxHP = addClamp(staged.BaseMaxHP, -lost*level.IncHP(staged.Class), level.MaxHPCap)
		staged.BaseMaxMP = addClamp(staged.BaseMaxMP, -lost*level.IncMP(staged.Class), level.MaxMPCap)
		staged.ScoreBonus = scoreBonusFor(&staged)
		d.deriveSkillBonus(&staged)
		// Keep allocated mastery and learned skills; only unspent points can
		// be withdrawn, without introducing a persisted point debt.
		staged.SpecialBonus = uint16(max(int32(staged.SpecialBonus)-2*lost, 0))
	}
	switch stage {
	case 1:
		staged.BaseMaxMP = addClamp(staged.BaseMaxMP, 80, level.MaxHPCap)
	case 3:
		staged.BaseMaxHP = addClamp(staged.BaseMaxHP, 80, level.MaxHPCap)
	case 4:
		staged.BaseMaxHP = addClamp(staged.BaseMaxHP, 60, level.MaxHPCap)
		staged.BaseMaxMP = addClamp(staged.BaseMaxMP, 60, level.MaxHPCap)
	}
	// Use the login derivation so level loss and crystal AC survive relog
	// identically, including stages whose only reward is defense.
	staged.BaseAC = playerBaseAC(&staged)
	consumeOneItem(&staged.Carry[src])
	d.refreshScore(&staged)
	d.saveArchQuest(w, s, e, staged, func(w *world.World, s *world.Session, saved bool) {
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
		if !saved {
			return
		}
		d.sendScore(w, s, e)
		d.sendEtc(w, s, e)
		d.playUnlockEmote(w, s)                                                     // SendEmotion(conn, 14, 3), :3449
		d.sendClientMessage(w, s, fmt.Sprintf(msgPlayQuest, d.itemNames[int(idx)])) // _DN_Play_Quest, :3451-3452
	})
}

const nnNeedBeforeQuest = "Antes voc\xea deve concluir a quest anterior." // _NN_Need_BeforeQuest (382)

// saveArchQuest commits rewards and consumed ingredients together before
// exposing success. UserWaitDB blocks repeated item/combine requests meanwhile.
func (d *Dispatcher) saveArchQuest(w *world.World, s *world.Session, e *world.Entity, staged world.Entity, then func(*world.World, *world.Session, bool)) {
	save := w.CharacterSaveFor(s, &staged)
	p := w.Persistence()
	s.Mode = world.UserWaitDB
	turn := w.SaveTurn(s.AccountID)
	w.Go(s, func() func(*world.World, *world.Session) {
		var err error
		turn(func() { err = p.SaveOnShutdown(context.Background(), save) })
		return func(w *world.World, s *world.Session) {
			s.Mode = world.UserPlay
			if err != nil {
				d.log.Warn("arch quest save failed", "conn", s.Conn, "err", err)
				d.sendChatText(w, s, "Nao foi possivel salvar a quest. Tente novamente.")
			} else {
				*e = staged
			}
			then(w, s, err == nil)
		}
	})
}
