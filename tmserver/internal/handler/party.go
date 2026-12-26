package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/level"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// defaultPartyDif is PARTY_DIF, the gameconfig.txt "partydif" (200 in the shipped
// config; _NN_Party_Level_Limit also says 200); /gm +partydif.
const defaultPartyDif = 200

// Party refusals (Language.txt 91/119/120/121/122/215), Windows-1252 bytes.
const (
	msgNotConnected        = "O jogador n\xe3o est\xe1 conectado."                                              // _NN_Not_Connected
	msgOtherPartysMember   = "Este jogador j\xe1 \xe9 membro de um grupo."                                      // _NN_Other_Partys_Member
	msgHaveOwnPartyAlready = "Este jogador j\xe1 criou um grupo."                                               // _NN_Have_Own_Party_Already
	msgDroppedPartyFirst   = "N\xe3o pode ingressar no grupo pois voc\xea j\xe1 possui um."                     // _NN_Dropped_Current_Party_First
	msgPartysFull          = "O grupo est\xe1 cheio."                                                           // _NN_Partys_Full
	msgPartyLevelLimit     = "Grupo \xe9 poss\xedvel somente para jogadores com diferen\xe7a de 200 n\xedveis." // _NN_Party_Level_Limit
)

// partyTierLevel is the level _MSG_SendReqParty compares: Mortal/Arch as is,
// celestial tiers shifted by MAX_CLEVEL (_MSG_SendReqParty.cpp:69-70).
func partyTierLevel(e *world.Entity) int {
	if isCelestialTier(e.ClassMaster) {
		return int(e.Level) + int(level.MaxCLevel)
	}
	return int(e.Level)
}

// partyLevelOK is the legacy party level rule shared by invite and accept:
// same tier, a level-1000+ side, or the target in [leader-dif, leader+dif).
func partyLevelOK(leader, target *world.Entity, dif int) bool {
	if leader.Level >= 1000 || target.Level >= 1000 || leader.ClassMaster == target.ClassMaster {
		return true
	}
	lvl, lead := partyTierLevel(target), partyTierLevel(leader)
	return lvl >= lead-dif && lvl < lead+dif
}

// sendReqParty handles _MSG_SendReqParty (0x037F): invite a player to a party.
// Legacy: SendReqParty (SendFunc.cpp:1546-1578).
func (d *Dispatcher) sendReqParty(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	e := w.Entity(s.Conn)
	if e == nil || e.HP <= 0 || s.Mode != world.UserPlay {
		return
	}
	var body protocol.MsgSendReqPartyBody
	if err := body.Decode(payload); err != nil {
		return
	}
	if int(body.PartyID) != s.Conn { // PartyID must be the inviter
		return
	}
	if e.Leader != 0 { // already a member elsewhere
		d.sendClientMessage(w, s, msgDroppedPartyFirst)
		return
	}
	target := int(body.Unk)
	if target == 0 && body.Target != 0 {
		target = int(body.Target)
	}
	if target <= 0 || target >= world.MaxUser {
		return
	}
	other := w.Session(target)
	te := w.Entity(target)
	if other == nil || other.Mode != world.UserPlay || te == nil {
		d.sendClientMessage(w, s, msgNotConnected)
		return
	}
	if te.Leader != 0 {
		d.sendClientMessage(w, s, msgOtherPartysMember)
		return
	}
	if partyMemberCount(te) > 0 {
		d.sendClientMessage(w, s, msgHaveOwnPartyAlready)
		return
	}
	if !partyLevelOK(e, te, d.partyDif) {
		d.sendClientMessage(w, s, msgPartyLevelLimit)
		return
	}
	if d.royaleHides(e.X, e.Y) { // no parties in the arena (_MSG_SendReqParty.cpp:74)
		return
	}
	te.LastReqParty = s.Conn // anti-forge gate for AcceptParty
	out := d.reqPartyBody(e, s.Conn)
	w.SendTo(other, protocol.Header{Type: protocol.MsgSendReqParty, ID: protocol.IDScene}, out.Encode())
}

// acceptParty handles _MSG_AcceptParty (0x03AB): join the inviter's party. The
// LastReqParty gate blocks forged accepts (PARTYHACK).
func (d *Dispatcher) acceptParty(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	e := w.Entity(s.Conn)
	if e == nil || s.Mode != world.UserPlay {
		return
	}
	if d.royaleHides(e.X, e.Y) { // _MSG_AcceptParty.cpp:98
		return
	}
	var body protocol.MsgAcceptPartyBody
	if err := body.Decode(payload); err != nil {
		return
	}
	leaderConn := int(body.LeaderID)
	if leaderConn <= 0 || leaderConn >= world.MaxUser {
		return
	}
	if e.LastReqParty != leaderConn { // forged accept without a matching invite
		d.log.Warn("PARTYHACK: accept without invite", "conn", s.Conn, "leader", leaderConn)
		w.AddCrackError(s, 1, 0)
		return
	}
	leaderSess, le := w.Session(leaderConn), w.Entity(leaderConn)
	// Refusals tell the invitee, in the legacy order (_MSG_AcceptParty.cpp:31-149).
	if leaderSess == nil || leaderSess.Mode != world.UserPlay || le == nil || cstr(body.MobName[:]) != le.Name {
		d.sendClientMessage(w, s, msgNotConnected)
		return
	}
	refusal := ""
	switch {
	case le.Leader != 0:
		refusal = msgOtherPartysMember
	case isInParty(e):
		refusal = msgDroppedPartyFirst
	case !partyLevelOK(le, e, d.partyDif):
		refusal = msgPartyLevelLimit
	}
	if refusal != "" {
		d.sendClientMessage(w, s, refusal)
		return
	}
	slot, ok := addMember(le, s.Conn)
	if !ok {
		d.sendClientMessage(w, s, msgPartysFull)
		return
	}
	e.Leader = leaderConn
	e.LastReqParty = 0
	d.syncAcceptedParty(w, leaderConn, s.Conn, slot+1)
}

// removeParty handles _MSG_RemoveParty (0x037E): members leave, leaders can
// kick a member, and a leader leaving promotes the next member when possible.
// Parm is the target; out of range or self means "me".
func (d *Dispatcher) removeParty(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	e := w.Entity(s.Conn)
	if e == nil {
		return
	}
	target := s.Conn
	if parm, ok := protocol.StandardParm(payload); ok && parm > 0 && int(parm) < world.MaxUser {
		target = int(parm)
	}
	if target != s.Conn && !hasMember(e, target) {
		target = s.Conn
	}
	if e.Leader != 0 {
		d.leaveParty(w, s.Conn)
		return
	}
	if target == s.Conn {
		d.leaderLeaveParty(w, s.Conn)
		return
	}
	d.kickPartyMember(w, s.Conn, target)
}

// SessionEnd unlinks a leaving connection from its party. It ports the
// RemoveParty(conn) the legacy runs on logout and on socket teardown
// (_MSG_CharacterLogout.cpp:23, CloseUser → Server.cpp:7654), which the port
// was missing: the leaver stayed a ghost in the leader's PartyList, so that
// leader read as "already partied" forever (isInParty) and a reused conn slot
// inherited the rows. Registered with world.SetSessionEndHandler and also called
// from characterLogout. Idempotent — the second run finds an empty party.
func (d *Dispatcher) SessionEnd(w *world.World, s *world.Session) {
	// A P2P trade dies with either side (CloseUser → RemoveTrade in the legacy):
	// the opponent gets _MSG_QuitTrade instead of a window bound to a ghost.
	if s.Trade.Active {
		d.removeTrade(w, s)
	}
	e := w.Entity(s.Conn)
	if e == nil || !isInParty(e) {
		return // nothing to unlink; don't push a party packet at a partyless client
	}
	if e.Leader != 0 {
		d.leaveParty(w, s.Conn)
		return
	}
	// Leaders (and solo pet holders) dissolve; leaderLeaveParty promotes the next
	// member and resyncs, like the synthetic AcceptParty at Server.cpp:8246-8260.
	d.leaderLeaveParty(w, s.Conn)
}

func (d *Dispatcher) reqPartyBody(e *world.Entity, partyID int) protocol.MsgSendReqPartyBody {
	body := protocol.MsgSendReqPartyBody{
		Class:    e.Class,
		PartyPos: 0,
		Level:    uint16(clampPartyWire(e.Level)),
		MaxHP:    uint16(partyHPWire(effectiveMaxHP(e))),
		HP:       uint16(partyHPWire(e.HP)),
		PartyID:  int16(partyID),
	}
	copy(body.MobName[:], e.Name)
	return body
}

func (d *Dispatcher) syncAcceptedParty(w *world.World, leaderConn, newMember, newMemberPartyPos int) {
	le := w.Entity(leaderConn)
	if le == nil {
		return
	}
	if partyMemberCount(le) == 1 {
		d.sendAddParty(w, leaderConn, leaderConn, 0)
		d.sendAddParty(w, newMember, newMember, newMemberPartyPos)
	}
	d.sendAddParty(w, newMember, leaderConn, 0)
	d.sendAddParty(w, leaderConn, newMember, newMemberPartyPos)
	for j, memberID := range le.PartyList {
		if memberID == 0 {
			continue
		}
		if memberID != newMember {
			d.sendAddParty(w, newMember, memberID, newMemberPartyPos)
		}
		d.sendAddParty(w, memberID, newMember, j+1)
	}
}

func (d *Dispatcher) leaveParty(w *world.World, conn int) {
	e := w.Entity(conn)
	if e == nil {
		return
	}
	leaderConn := e.Leader
	// A member's summons occupy slots in the LEADER's PartyList (summon.go:205),
	// so cutting the bond without reaping them leaves them alive and untracked —
	// the next evocation then counts zero pets and spawns a whole new set (#234).
	d.despawnSummonsOf(w, leaderConn, conn)
	d.despawnSummonsOf(w, conn, 0)
	e.Leader = 0
	e.PartyList = [world.MaxParty]int{}
	d.sendRemoveParty(w, conn, 0)
	if le := w.Entity(leaderConn); le != nil {
		removeMember(le, conn)
		for _, m := range le.PartyList {
			if m == 0 {
				continue
			}
			d.sendRemoveParty(w, m, conn)
		}
		d.sendRemoveParty(w, leaderConn, conn)
	}
}

func (d *Dispatcher) kickPartyMember(w *world.World, leaderConn, conn int) {
	e := w.Entity(conn)
	le := w.Entity(leaderConn)
	if e == nil || le == nil || e.Leader != leaderConn {
		return
	}
	d.despawnSummonsOf(w, leaderConn, conn) // same reaping as leaveParty (#234)
	d.despawnSummonsOf(w, conn, 0)
	e.Leader = 0
	e.PartyList = [world.MaxParty]int{}
	removeMember(le, conn)
	d.sendRemoveParty(w, conn, 0)
	d.sendRemoveParty(w, leaderConn, conn)
	for _, m := range le.PartyList {
		if m != 0 {
			d.sendRemoveParty(w, m, conn)
		}
	}
}

func (d *Dispatcher) leaderLeaveParty(w *world.World, leaderConn int) {
	le := w.Entity(leaderConn)
	if le == nil {
		return
	}
	// Every summon in the list goes, whoever evoked it. The legacy only deletes
	// the leaver's own and merely zeroes Summoner on the rest (Server.cpp:8237-8243),
	// relying on its global Type-24 sweep to reap them; here the lifespan ticks
	// inside summonTick, which is gated on Summoner != 0 (mobai.go:61), so copying
	// that would leak permanent ownerless mobs. This branch is also the solo-BM
	// path — a pet holder has Leader == 0, so RemoveParty lands here (#234).
	d.despawnSummonsOf(w, leaderConn, 0)
	members := partyMembers(le)
	le.PartyList = [world.MaxParty]int{}
	for _, memberID := range members {
		if me := w.Entity(memberID); me != nil && me.Leader == leaderConn {
			me.Leader = 0
			me.PartyList = [world.MaxParty]int{}
		}
		d.sendRemoveParty(w, memberID, 0)
	}
	d.sendRemoveParty(w, leaderConn, 0)
	if len(members) == 0 {
		return
	}
	newLeader := members[0]
	nle := w.Entity(newLeader)
	if nle == nil {
		return
	}
	transferRuneQuestLeader(w, leaderConn, le.Name, newLeader, nle.Name)
	nle.Leader = 0
	nle.PartyList = [world.MaxParty]int{}
	for _, memberID := range members[1:] {
		me := w.Entity(memberID)
		if me == nil {
			continue
		}
		slot, ok := addMember(nle, memberID)
		if !ok {
			return
		}
		me.Leader = newLeader
		d.syncAcceptedParty(w, newLeader, memberID, slot+1)
	}
}

// sendRemoveParty ports SendRemoveParty (SendFunc.cpp:1616-1640).
func (d *Dispatcher) sendRemoveParty(w *world.World, conn, connExit int) {
	if conn <= 0 || conn >= world.MaxUser {
		return
	}
	if ms := w.Session(conn); ms != nil && ms.Mode == world.UserPlay {
		body := protocol.MsgRemovePartyBody{LeaderConn: int16(connExit)}
		w.SendTo(ms, protocol.Header{Type: protocol.MsgRemoveParty, ID: protocol.IDScene}, body.Encode())
	}
}

// addMember puts conn in the leader's first free party slot (idempotent).
func addMember(leader *world.Entity, conn int) (int, bool) {
	for i := range leader.PartyList {
		if leader.PartyList[i] == conn {
			return i, true
		}
		if leader.PartyList[i] == 0 {
			leader.PartyList[i] = conn
			return i, true
		}
	}
	return -1, false
}

func removeMember(leader *world.Entity, conn int) {
	for i := range leader.PartyList {
		if leader.PartyList[i] == conn {
			leader.PartyList[i] = 0
		}
	}
}

func hasMember(leader *world.Entity, conn int) bool {
	for _, memberID := range leader.PartyList {
		if memberID == conn {
			return true
		}
	}
	return false
}

func partyMemberCount(leader *world.Entity) int {
	n := 0
	for _, memberID := range leader.PartyList {
		if memberID != 0 {
			n++
		}
	}
	return n
}

func partyMembers(leader *world.Entity) []int {
	members := make([]int, 0, world.MaxParty)
	for _, memberID := range leader.PartyList {
		if memberID > 0 && memberID < world.MaxUser {
			members = append(members, memberID)
		}
	}
	return members
}

func isInParty(e *world.Entity) bool {
	return e.Leader != 0 || partyMemberCount(e) != 0
}

// sendAddParty ports SendAddParty (SendFunc.cpp:1580-1614).
func (d *Dispatcher) sendAddParty(w *world.World, recipientID, entryID, partyPos int) {
	if recipientID <= 0 || recipientID >= world.MaxUser {
		return
	}
	rs := w.Session(recipientID)
	entry := w.Entity(entryID)
	if rs == nil || rs.Mode != world.UserPlay || entry == nil {
		return
	}
	leaderConn := uint16(30000)
	if partyPos == 0 {
		leaderConn = uint16(entryID)
	}
	body := protocol.MsgCNFAddPartyBody{
		LeaderConn: leaderConn,
		Level:      uint16(clampPartyWire(entry.Level)),
		MaxHP:      uint16(partyHPWire(effectiveMaxHP(entry))),
		HP:         uint16(partyHPWire(entry.HP)),
		PartyID:    uint16(entryID),
		Target:     52428,
	}
	copy(body.MobName[:], entry.Name)
	w.SendTo(rs, protocol.Header{Type: protocol.MsgCNFAddParty, ID: protocol.IDScene}, body.Encode())
}

func partyHPWire(v int32) int32 {
	if v < 0 {
		return 0
	}
	if v > 32000 {
		v = (v + 1) / 100
	}
	return clampPartyWire(v)
}

func clampPartyWire(v int32) int32 {
	if v < 0 {
		return 0
	}
	if v > 0xFFFF {
		return 0xFFFF
	}
	return v
}
