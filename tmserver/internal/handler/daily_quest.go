package handler

import (
	"fmt"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/level"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Quest Diária (ProcessDBMessage.cpp:1055-1125, MobKilled.cpp:2527-2630). Three
// legacy bugs are fixed at the user's request (01/12): the save wrote all three
// counters into the first one, a new draw kept the old counters, and the EXP
// notice printed the gold value. A reward with no free slot waits instead of
// being lost.
const (
	dailyQuestPool   = 5 // rand()%5+1: only quests 1..5 are ever drawn
	dailyQuestPeriod = 24 * 60 * 60
)

// dailyQuestLogin draws a quest when a day has passed since the last draw and
// shows the active one.
func (d *Dispatcher) dailyQuestLogin(w *world.World, s *world.Session, now time.Time) {
	if len(d.dailyQuests) == 0 {
		return
	}
	if s.DailyQuest == nil {
		s.DailyQuest = &world.DailyQuest{}
	}
	q := s.DailyQuest
	if now.Unix() > q.LastTime+dailyQuestPeriod {
		if def, ok := d.dailyQuests[w.Rand().Intn(dailyQuestPool)+1]; ok {
			*q = world.DailyQuest{Index: def.Index, LastTime: now.Unix()}
		}
	}
	def, ok := d.dailyQuests[int(q.Index)]
	// SendQuest (SendFunc.cpp:67, called at ProcessDBMessage.cpp:1059): the sheet
	// goes out on every login, even with no active quest (zeroed counters).
	d.sendDailyQuest(w, s, protocol.MsgDailyQuestSync, def)
	if !ok {
		return
	}
	d.sendDailyQuest(w, s, protocol.MsgDailyQuest, def)
	sendPanelLine(w, s, "Quest Diaria:", colorGreenYellow)
	sendPanelLine(w, s, "Mate os monstros:", colorGolden)
	sendPanelLine(w, s, fmt.Sprintf("%s(%d), %s(%d) e %s(%d).",
		d.itemNames[int(def.Mob[0])], def.Qty[0],
		d.itemNames[int(def.Mob[1])], def.Qty[1],
		d.itemNames[int(def.Mob[2])], def.Qty[2]), colorWhite)
	sendPanelLine(w, s, "Receba:", colorGolden)
	sendPanelLine(w, s, d.dailyQuestRewardName(def), colorWhite)
	sendPanelLine(w, s, fmt.Sprintf("%d de EXP & %d de Gold.", def.Exp, def.Gold), colorWhite)
}

// dailyQuestRewardName is the reward item with its quantity; most rewards carry
// none in QuestDiaria.txt, and "(qnt. 0)" read as no reward at all.
func (d *Dispatcher) dailyQuestRewardName(def content.DailyQuest) string {
	if qty := def.Effects[0][1]; qty > 0 {
		return fmt.Sprintf("%s (qnt. %d)", d.itemNames[int(def.Item)], qty)
	}
	return d.itemNames[int(def.Item)]
}

func (d *Dispatcher) sendDailyQuest(w *world.World, s *world.Session, t protocol.Type, def content.DailyQuest) {
	q := s.DailyQuest
	data := protocol.DailyQuestData{Index: q.Index, Count: q.Counts, Max: def.Qty}
	if t != protocol.MsgDailyQuestProgress { // the kill update leaves the rewards zeroed
		data.Items, data.Exp, data.Gold = int16(def.Effects[0][1]), int32(def.Exp), def.Gold
	}
	w.SendTo(s, protocol.Header{Type: t, ID: uint16(s.Conn)}, protocol.EncodeDailyQuest(data))
}

// dailyQuestKill counts a monster killed by e towards its account's quest and
// pays the reward once all three quotas are met.
func (d *Dispatcher) dailyQuestKill(w *world.World, s *world.Session, e, mob *world.Entity) {
	if s == nil || s.DailyQuest == nil {
		return
	}
	q := s.DailyQuest
	def, ok := d.dailyQuests[int(q.Index)]
	if q.Index == 0 || !ok {
		return
	}
	face := mobFace(mob)
	done := true
	for i := range q.Counts {
		if face == int(def.Mob[i]) && q.Counts[i] < def.Qty[i] {
			q.Counts[i]++
			w.SendTo(s, protocol.Header{Type: protocol.MsgMobCounter, ID: uint16(s.Conn)},
				protocol.EncodeMobCounter(q.Counts[i], def.Qty[i]))
			d.sendDailyQuest(w, s, protocol.MsgDailyQuestProgress, def)
		}
		done = done && q.Counts[i] >= def.Qty[i]
	}
	if !done {
		return
	}
	slot := firstEmptyAccessibleCarry(e)
	if slot < 0 {
		return // paid on a later kill, once a slot is free
	}
	item := world.Item{Index: def.Item}
	for i, ef := range def.Effects {
		item.Effects[i] = world.Effect{Effect: ef[0], Value: ef[1]}
	}
	q.Index = 0
	e.Carry[slot] = item
	d.sendSlot(w, s, world.ItemPlaceCarry, slot, item)
	e.Coin = int32(min(int64(e.Coin)+int64(def.Gold), int64(coinCap)))
	if !archExpLocked(e) {
		e.Exp = min(e.Exp+def.Exp, level.MaxExp)
		d.applyLevelUps(w, s, e)
	}
	d.sendEtc(w, s, e)
	sendPanelLine(w, s, fmt.Sprintf("Adquiriu %d de exp", def.Exp), expPanelDefaultColor)
	sendPanelLine(w, s, fmt.Sprintf("Adquiriu %d de gold", def.Gold), colorYellow)
	d.sendClientMessage(w, s, fmt.Sprintf("Voc\xea recebeu [%s] por concluir a miss\xe3o di\xe1ria.",
		d.dailyQuestRewardName(def)))
	d.sendDailyQuest(w, s, protocol.MsgDailyQuestProgress, def)
	w.SaveCharacterAsync(s) // reward and quest state commit together
}
