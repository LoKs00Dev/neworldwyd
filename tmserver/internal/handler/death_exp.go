package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/level"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Death EXP texts (Language.txt 141/142), Windows-1252 bytes.
const (
	msgBelowFreeExp = "Abaixo de n\xedvel 20 n\xe3o h\xe1 perda de EXP." // _NN_Below_lv20_No_Exp_Loss
	msgLoseExp      = "Voc\xea perdeu %d pontos de experi\xeancia."      // _DN_lose_D_exp
)

// bankDeathExp is the legacy death penalty: the loss becomes debt in ExpHold,
// never more than the EXP held, and Exp itself stays (MobKilled.cpp:3248-3256).
func (d *Dispatcher) bankDeathExp(e *world.Entity, loss int64) {
	if loss > 0 {
		e.ExpHold += min(loss, e.Exp)
	}
}

// sendDeathExpNotice tells the victim what the death cost (MobKilled.cpp:3258-3266):
// a protected mortal below FREEEXP hears it lost nothing, otherwise the loss.
func (d *Dispatcher) sendDeathExpNotice(w *world.World, s *world.Session, e *world.Entity, loss int64) {
	if s == nil {
		return
	}
	if e.ClassMaster == classMasterMortal && e.Level < freeExpLevel {
		d.sendClientMessage(w, s, msgBelowFreeExp)
	} else if loss > 0 {
		d.sendClientMessage(w, s, fmt.Sprintf(msgLoseExp, loss))
	}
}

// mobDeathExpLoss is the legacy PvE death penalty from MobKilled.cpp. The
// server subtracts it immediately; the client is refreshed by sendEtc.
func mobDeathExpLoss(victimLevel int32, classMaster, pkPoint uint8) int64 {
	// New mortal characters are protected by the legacy FREEEXP gate.
	if classMaster == classMasterMortal && victimLevel < 35 {
		return 0
	}

	alpha := level.NextLevelExpTier(victimLevel, classMaster) -
		level.NextLevelExpTier(victimLevel-1, classMaster)
	if alpha <= 0 {
		return 0
	}
	divisor := int64(20)
	switch {
	case victimLevel >= 250:
		divisor = 100
	case victimLevel >= 200:
		divisor = 85
	case victimLevel >= 150:
		divisor = 70
	case victimLevel >= 100:
		divisor = 55
	case victimLevel >= 90:
		divisor = 50
	case victimLevel >= 80:
		divisor = 45
	case victimLevel >= 70:
		divisor = 40
	case victimLevel >= 60:
		divisor = 35
	case victimLevel >= 50:
		divisor = 30
	case victimLevel >= 40:
		divisor = 25
	case victimLevel >= 30:
		divisor = 22
	}
	loss := alpha / divisor
	if loss > 150000 {
		loss = 150000
	}
	if pkPoint > 10 && pkPoint <= 25 {
		loss *= 3
	} else {
		loss *= 5
	}
	if loss > 30000 {
		loss = 30000
	}
	return loss
}
