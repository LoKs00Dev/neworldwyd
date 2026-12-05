package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// fairySkill maps the attack fairies in Equip[13] to the skill they cast
// (Server.cpp:4970-5070): 753 → 32, 769 → 34, 1726 → 36.
var fairySkill = map[int16]int16{753: 32, 769: 34, 1726: 36}

// fairyAttack is the fairy branch of ProcessAffect: every affect tick the fairy
// forges a skill attack at the player's CurrentTarget and feeds it through the
// normal attack path with SkipCheckTick (sm.Dam[0].Damage = -1, Motion 254),
// which applies the usual PvP gates on top of the ones below.
func (d *Dispatcher) fairyAttack(w *world.World, s *world.Session, e *world.Entity) {
	skill, ok := fairySkill[e.Equip[fairyEquipSlot].Index]
	if !ok || s.CurrentTarget == 0 || e.HP <= 0 {
		return
	}
	tid := s.CurrentTarget
	if tid == s.Conn || !d.fairyCanTarget(w, e, tid) {
		s.CurrentTarget = 0
		return
	}
	body := protocol.MsgAttackBody{
		CurrentHp: e.HP, PosX: uint16(e.X), PosY: uint16(e.Y), TargetX: uint16(e.X), TargetY: uint16(e.Y),
		AttackerID: uint16(s.Conn), Motion: 254, CurrentMp: -2, SkillIndex: skill,
		Dam: []protocol.DamEntry{{TargetID: int32(tid), Damage: damSkill}},
	}
	d.attack(w, s, protocol.Header{Type: protocol.MsgAttackOne, ID: uint16(s.Conn), ClientTick: protocol.SkipCheckTick}, body.Encode())
}

// fairyCanTarget is the legacy target filter (Server.cpp:4985-5060): monsters
// (not pets) anywhere; players only while the owner is in PK mode on a PvP tile
// (0x40 under the owner), never a hidden (Rsv 0x10) or merchant-GM target; never
// the same party leader or guild; same kingdom clan (7/7, 8/8) only for players
// in PK mode.
func (d *Dispatcher) fairyCanTarget(w *world.World, e *world.Entity, tid int) bool {
	t := w.Entity(tid)
	if t == nil || t.Mode == world.MobEmpty || t.HP <= 0 || chebyshev(e.X, e.Y, t.X, t.Y) > world.ViewRange {
		return false
	}
	player := world.IsPlayer(tid)
	pvpTile := d.pvpArenaTile(e.X, e.Y)
	if (!pvpTile && (player || t.Clan == 4)) || (!e.PKMode && player) {
		return false
	}
	leader, tleader := e.Leader, t.Leader
	if leader == 0 {
		leader = e.ID
	}
	if tleader == 0 {
		tleader = tid
	}
	guild, tguild := int(e.Guild), int(t.Guild)
	if s := w.Session(e.ID); s != nil && s.GuildDisable {
		guild = 0
	}
	if ts := w.Session(tid); ts != nil && ts.GuildDisable {
		tguild = 0
	}
	if guild == 0 && tguild == 0 {
		guild = -1
	}
	if leader == tleader || guild == tguild {
		return false
	}
	if player && (!pvpTile || t.Rsv&world.RsvHide != 0 || t.Level >= legacyMaxLevel && t.Merchant&1 != 0) {
		return false
	}
	if sameKingdom(e.Clan, t.Clan) && (!e.PKMode || !player) {
		return false
	}
	return true
}
