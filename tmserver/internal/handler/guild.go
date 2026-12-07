package handler

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Guild costs and ranks (lote2-party-guilda-guerra.md and
// _MSG_MessageWhisper.cpp guild command blocks).
const (
	guildInviteCost  = 4_000_000
	guildSpecialCost = 100_000_000
	guildCreateCost  = 100_000_000
	guildSubCost     = 100_000_000
	guildLeaderLevel = 9
	guildNameMaxLen  = 16
)

// inviteGuild handles _MSG_InviteGuild (0x03D5, MSG_STANDARDPARM2:
// Parm1=TargetID, Parm2=InviteType): add a same-clan, guildless player to the
// inviter's guild for a gold cost.
func (d *Dispatcher) inviteGuild(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	e := w.Entity(s.Conn)
	if e == nil || s.Mode != world.UserPlay {
		return
	}
	p1, p2, ok := protocol.StandardParm2(payload)
	if !ok {
		return
	}
	target, inviteType := int(p1), int(p2)
	if target <= 0 || target >= world.MaxUser || inviteType < 0 || inviteType >= 4 {
		return
	}
	if e.Guild == 0 || e.GuildLevel == 0 {
		return
	}
	if inviteType != 0 && e.GuildLevel != guildLeaderLevel {
		return
	}
	if d.now().Weekday() == time.Sunday {
		d.sendClientMessage(w, s, nnNotOnSunday)
		return
	}
	other, te := w.Session(target), w.Entity(target)
	if other == nil || other.Mode != world.UserPlay || te == nil {
		return
	}
	if te.Guild != 0 || te.Clan != e.Clan {
		return
	}
	cost := int32(guildInviteCost)
	if inviteType != 0 {
		cost = guildSpecialCost
	}
	if e.Coin < cost {
		d.notify(w, s, NoticeNotEnoughCoin)
		return
	}

	e.Coin -= cost
	te.Guild = e.Guild
	te.GuildLevel = 0
	inheritGuildCitizen(w, te) // members share the leader's channel (ProcessDBMessage.cpp:781)
	d.refreshGuildTag(w, target)
	d.sendEtc(w, s, e)
	d.sendClientMessage(w, other, fmt.Sprintf(snJoinGuild, d.guildDisplayName(w, e.Guild))) // _MSG_InviteGuild.cpp:90
	w.SaveCharacterAsync(s)
	w.SaveCharacterAsync(other)
	d.persistGuildMember(w, s, other, te)
}

func (d *Dispatcher) createGuild(w *world.World, s *world.Session, args []byte) {
	e := w.Entity(s.Conn)
	if e == nil || s.Mode != world.UserPlay {
		return
	}
	name := strings.TrimSpace(cstr(args))
	// Gate order and panel texts of _MSG_MessageWhisper.cpp:189-224; the
	// legacy derives Clan from the cape (Basedef.cpp:3212-3247).
	clan := kingClanFromCape(e.Clan, e.Equip[capeEquipSlot].Index)
	switch {
	case !validGuildName(name):
		return
	case e.Coin < guildCreateCost:
		d.sendClientMessage(w, s, fmt.Sprintf("Voc\xea precisa de %d Gold.", guildCreateCost)) // _DN_D_Cost (204)
		return
	case e.Guild != 0:
		return
	case clan != clanHekalotia && clan != clanAkelonia:
		d.sendClientMessage(w, s, "Voc\xea Ter\xe1 que pertencer a um dos Reinos para poder criar guilda!") // _NN_GUILDCREATECLAN (535)
		return
	case e.Citizen == 0:
		d.sendClientMessage(w, s, "Voc\xea n\xe3o possui cidadania.") // _DN_NO_TOWNSPEOPLE (513)
		return
	case d.now().Weekday() == time.Sunday:
		d.sendClientMessage(w, s, "N\xe3o \xe9 permitido criar guilda aos domingos!") // _NN_GUILDCREATEWEEK (549)
		return
	}
	accountID, slot, charName, citizen, serverIndex := s.AccountID, s.Slot, e.Name, e.Citizen, d.serverIndex
	p := w.Persistence()
	s.Mode = world.UserWaitDB
	w.Go(s, func() func(*world.World, *world.Session) {
		guild, ok, err := p.CreateGuild(context.Background(), accountID, slot, charName, name, clan, citizen, serverIndex, guildCreateCost)
		return func(w *world.World, s *world.Session) {
			if s.Mode == world.UserWaitDB {
				s.Mode = world.UserPlay
			}
			e := w.Entity(s.Conn)
			if e == nil {
				return
			}
			if err != nil {
				d.log.Warn("create guild failed", "conn", s.Conn, "guild", name, "err", err)
				d.notify(w, s, NoticeDBError)
				return
			}
			if !ok || guild.ID == 0 || e.Guild != 0 {
				return
			}
			e.Coin -= guildCreateCost
			e.Guild = guild.ID
			e.GuildLevel = guildLeaderLevel
			// Legacy /create calls BASE_InitializeGuildName so the name is live at once.
			w.SetGuildName(guild.ID, name)
			w.SetGuildCitizen(guild.ID, e.Citizen)
			d.sendEtc(w, s, e)
			d.refreshGuildTag(w, s.Conn)
			w.SaveCharacterAsync(s)
			d.sendClientMessage(w, s, fmt.Sprintf(snCreateGuild, name)) // _MSG_MessageWhisper.cpp /create
		}
	})
}

func validGuildName(name string) bool {
	if name == "" || len(name) > guildNameMaxLen {
		return false
	}
	return !strings.ContainsRune(name, 0)
}

func (d *Dispatcher) subcreate(w *world.World, s *world.Session, args []byte) {
	e := w.Entity(s.Conn)
	if e == nil || s.Mode != world.UserPlay || e.Guild == 0 {
		return
	}
	fields := strings.Fields(cstr(args))
	if len(fields) < 1 {
		return
	}
	targetSession, target := w.SessionByName(fields[0])
	if targetSession == nil || target == nil || target.ID == s.Conn {
		d.notify(w, s, NoticeNotConnected)
		return
	}
	if targetSession.Mode != world.UserPlay {
		return
	}
	// Gate order of _MSG_MessageWhisper.cpp:317-352.
	switch {
	case target.Guild != e.Guild:
		return
	case e.GuildLevel != guildLeaderLevel:
		d.sendClientMessage(w, s, nnOnlyMasterChallenge)
		return
	case target.GuildLevel != 0:
		d.sendClientMessage(w, s, nnNoGuildMedal)
		return
	case e.Coin < guildSubCost:
		d.sendClientMessage(w, s, fmt.Sprintf("Voc\xea precisa de %d Gold.", guildSubCost)) // _DN_D_Cost (204)
		return
	}
	subName := ""
	if len(fields) > 1 {
		subName = fields[1] // _MSG_MessageWhisper.cpp:309 reads it; only we keep it
		if !validSubGuildName(subName) {
			d.sendClientMessage(w, s, nnBadSubName)
			return
		}
	}
	p := w.Persistence()
	guildID := e.Guild
	leaderConn, targetConn := s.Conn, target.ID
	leaderSession, memberSession := s, targetSession
	leaderAccountID, leaderSlot := s.AccountID, s.Slot
	accountID, slot, targetName := targetSession.AccountID, targetSession.Slot, target.Name
	s.Mode = world.UserWaitDB
	targetSession.Mode = world.UserWaitDB
	w.GoDetached(func() func(*world.World) {
		level, ok, err := p.PromoteGuildMember(context.Background(), guildID, leaderAccountID, leaderSlot, accountID, slot, guildSubCost, subName)
		return func(w *world.World) {
			ls := w.Session(leaderConn)
			if ls != leaderSession {
				ls = nil
			}
			ts := w.Session(targetConn)
			if ts != memberSession {
				ts = nil
			}
			if ls != nil && ls.Mode == world.UserWaitDB {
				ls.Mode = world.UserPlay
			}
			if ts != nil && ts.Mode == world.UserWaitDB {
				ts.Mode = world.UserPlay
			}
			if err != nil {
				d.log.Warn("subcreate failed", "conn", leaderConn, "target", targetName, "err", err)
				if ls != nil {
					d.notify(w, ls, NoticeDBError)
				}
				return
			}
			if !ok || level < 6 || level > 8 {
				return
			}
			w.SetGuildSubName(guildID, level, subName)
			if ls != nil {
				if le := w.Entity(leaderConn); le != nil {
					le.Coin -= guildSubCost
					d.sendEtc(w, ls, le)
					w.SaveCharacterAsync(ls)
				}
			}
			if ts != nil {
				if te := w.Entity(targetConn); te != nil && te.Guild == guildID {
					te.GuildLevel = level
					d.refreshGuildTag(w, te.ID)
					w.SaveCharacterAsync(ts)
				}
			}
		}
	})
}

const nnBadSubName = "Nome de subguilda inv\xe1lido (at\xe9 16 letras ou n\xfameros)."

// validSubGuildName keeps the name printable ASCII: it travels as a proto
// string (must be UTF-8) and the client reads Windows-1252.
func validSubGuildName(name string) bool {
	if name == "" || len(name) > guildNameMaxLen {
		return false
	}
	for i := 0; i < len(name); i++ {
		if name[i] < 0x21 || name[i] > 0x7e {
			return false
		}
	}
	return true
}

func (d *Dispatcher) handoverGuild(w *world.World, s *world.Session, args []byte) {
	e := w.Entity(s.Conn)
	if e == nil || s.Mode != world.UserPlay || e.Guild == 0 || e.GuildLevel != guildLeaderLevel {
		return
	}
	name := strings.TrimSpace(cstr(args))
	targetSession, target := w.SessionByName(name)
	if targetSession == nil || target == nil || target.ID == s.Conn {
		d.notify(w, s, NoticeNotConnected)
		return
	}
	if targetSession.Mode != world.UserPlay {
		return
	}
	if target.Guild != e.Guild {
		return
	}
	guildID := e.Guild
	oldAccountID, oldSlot := s.AccountID, s.Slot
	newAccountID, newSlot := targetSession.AccountID, targetSession.Slot
	leaderConn, targetConn := s.Conn, target.ID
	leaderSession, memberSession := s, targetSession
	p := w.Persistence()
	s.Mode = world.UserWaitDB
	targetSession.Mode = world.UserWaitDB
	w.GoDetached(func() func(*world.World) {
		err := p.TransferGuildLeader(context.Background(), guildID, oldAccountID, oldSlot, newAccountID, newSlot)
		return func(w *world.World) {
			ls := w.Session(leaderConn)
			if ls != leaderSession {
				ls = nil
			}
			ts := w.Session(targetConn)
			if ts != memberSession {
				ts = nil
			}
			if ls != nil && ls.Mode == world.UserWaitDB {
				ls.Mode = world.UserPlay
			}
			if ts != nil && ts.Mode == world.UserWaitDB {
				ts.Mode = world.UserPlay
			}
			if err != nil {
				d.log.Warn("handover guild failed", "conn", leaderConn, "guild", guildID, "err", err)
				if ls != nil {
					d.notify(w, ls, NoticeDBError)
				}
				return
			}
			// The legacy zeroes the guild's fame on every handover
			// (_MSG_MessageWhisper.cpp:493 GuildInfo.Fame = 0).
			d.setGuildFame(w, guildID, 0)
			if ls != nil {
				if le := w.Entity(leaderConn); le != nil && le.Guild == guildID {
					le.GuildLevel = 0
					d.clearCrown(w, ls, le) // the ex-leader loses the crown (_MSG_MessageWhisper.cpp:481)
					d.refreshGuildTag(w, leaderConn)
					w.SaveCharacterAsync(ls)
				}
			}
			if ts != nil {
				if te := w.Entity(targetConn); te != nil && te.Guild == guildID {
					te.GuildLevel = guildLeaderLevel
					d.refreshGuildTag(w, targetConn)
					w.SaveCharacterAsync(ts)
				}
			}
		}
	})
}

// leaveGuild handles /sair and /abandonar. /expulsar <char> is handled by
// kickGuild; bare /expulsar keeps the legacy self-leave behavior.
func (d *Dispatcher) leaveGuild(w *world.World, s *world.Session) {
	e := w.Entity(s.Conn)
	if e == nil || e.Guild == 0 {
		return
	}
	e.Guild = 0
	e.GuildLevel = 0
	d.refreshGuildTag(w, s.Conn)
	w.SaveCharacterAsync(s)
	d.persistLeaveGuild(w, s)
}

func (d *Dispatcher) kickGuild(w *world.World, s *world.Session, args []byte) {
	e := w.Entity(s.Conn)
	if e == nil || e.Guild == 0 || e.GuildLevel == 0 {
		return
	}
	name := strings.TrimSpace(cstr(args))
	if name == "" {
		d.leaveGuild(w, s)
		return
	}
	targetSession, target := w.SessionByName(name)
	if targetSession == nil || target == nil {
		d.notify(w, s, NoticeNotConnected)
		return
	}
	if target.Guild != e.Guild || target.ID == s.Conn {
		return
	}
	if e.GuildLevel <= target.GuildLevel {
		d.sendClientMessage(w, s, nnOnlyGuildMaster)
		return
	}
	target.Guild = 0
	target.GuildLevel = 0
	d.refreshGuildTag(w, target.ID)
	w.SaveCharacterAsync(targetSession)
	d.persistLeaveGuild(w, targetSession)
	// DoDeprivate (Server.cpp:8782-8783) tells both sides.
	d.sendClientMessage(w, targetSession, nnDisqualifiedByMaster)
	d.sendClientMessage(w, s, nnDisqualify)
}

// Guild notices (Release/TMsrv/run/Language.txt, cp1252).
const (
	snJoinGuild            = "Voc\xea entrou na Guilda %s."                                         // _SN_JOINGUILD (422)
	snCreateGuild          = "Guilda %s foi criada."                                                // _SN_CREATEGUILD (421)
	nnDisqualifiedByMaster = "Desclassificado pelo Mestre de Guilda."                               // _NN_Disqualified_By_Guild_Master (145)
	nnDisqualify           = "Voc\xea tomou o requerimento do advers\xe1rio."                       // _NN_Disqualify (146)
	nnOnlyMasterChallenge  = "Somente o mestre de guilda pode desafiar para uma guerra de guildas." // _NN_Only_Guild_Master_can (24)
	nnOnlyGuildMaster      = "Uso restrito ao Mestre de Guilda."                                    // _NN_Only_Guild_Master_Can (144)
	nnNoGuildMedal         = "O usu\xe1rio n\xe3o possui a medalha de l\xedder de guilda."          // _NN_Haven_Guild_Medal (147)
	nnNotOnSunday          = "N\xe3o \xe9 possivel utilizar domingo."                               // _NN_NotEquip_Saturday (390)
)

func (d *Dispatcher) summonGuild(w *world.World, s *world.Session) {
	e := w.Entity(s.Conn)
	if e == nil {
		return
	}
	if e.GuildLevel == 0 {
		d.sendClientMessage(w, s, nnOnlyGuildMaster) // _MSG_MessageWhisper.cpp:910
		return
	}
	if e.Guild == 0 || world.Village(e.X, e.Y) < 0 {
		return
	}
	count := 0
	w.ForEachPlaying(s.Conn, func(ts *world.Session, te *world.Entity) {
		if count >= 350 || te.Guild != e.Guild {
			return
		}
		x, y := e.X+int16(w.Rand().Intn(3)), e.Y+int16(w.Rand().Intn(3))
		if ex, ey, ok := w.EmptyCellNear(x, y); ok {
			x, y = ex, ey
		}
		d.doTeleport(w, ts, x, y)
		count++
	})
}

// guildIndex is /index: the leader reads the guild id and fame
// (_MSG_MessageWhisper.cpp:97-111).
func (d *Dispatcher) guildIndex(w *world.World, s *world.Session) {
	e := w.Entity(s.Conn)
	if e == nil {
		return
	}
	if e.Guild == 0 || e.GuildLevel != guildLeaderLevel {
		d.sendClientMessage(w, s, nnOnlyMasterChallenge)
		return
	}
	gi, _ := w.GuildInfo(e.Guild)
	d.sendClientMessage(w, s, fmt.Sprintf("Guild ID [%d] Fama Atual [%d]", e.Guild, gi.Fame))
}

func (d *Dispatcher) guildTax(w *world.World, s *world.Session, text string) bool {
	e := w.Entity(s.Conn)
	if e == nil || e.Guild == 0 || e.GuildLevel != guildLeaderLevel {
		return true
	}
	fields := strings.Fields(text)
	if len(fields) != 2 {
		return true
	}
	now := d.now()
	for i := range d.guildZones {
		z := &d.guildZones[i]
		if z.ChargeGuild != e.Guild {
			continue
		}
		// The panels below are the legacy replies (_MSG_MessageChat.cpp:78-98).
		tax, ok := parseSmallInt(fields[1])
		if !ok || tax < 0 || tax > 30 {
			d.sendClientMessage(w, s, msgGuildTaxRange)
			break
		}
		if sameDate(d.taxChangedAt[i], now) {
			d.sendClientMessage(w, s, msgGuildTaxOnce)
			break
		}
		z.CityTax = uint8(tax)
		d.taxChangedAt[i] = now
		d.persistGuildZone(w, s, *z)
		d.sendClientMessage(w, s, fmt.Sprintf("A taxa foi ajustada para %d%%.", tax)) // _DD_Set_Guild_Tax (169)
		break
	}
	return true
}

const (
	msgGuildTaxRange = "Para ajustar a taxa de imposto, digite um valor entre 5 e 25." // _NN_Guild_Tax_0_to_30 (168)
	msgGuildTaxOnce  = "S\xf3 \xe9 poss\xedvel uma vez ao dia."                        // _NN_Only_Once_Per_Day (174)
)

// sameDate reports whether a and b fall on the same calendar day, used to
// gate guildtax to one change per day (lote2-chat.md: TaxChanged[i]).
func sameDate(a, b time.Time) bool {
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

func parseSmallInt(s string) (int, bool) {
	n := 0
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, true
}

// guildAlly handles _MSG_GuildAlly (0x0E12).
func (d *Dispatcher) guildAlly(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	d.guildRelay(w, s, payload, world.GuildRelationAlly)
}

// war handles _MSG_War (0x0E0E).
func (d *Dispatcher) war(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	d.guildRelay(w, s, payload, world.GuildRelationWar)
}

func (d *Dispatcher) guildRelay(w *world.World, s *world.Session, payload []byte, kind world.GuildRelationKind) {
	e := w.Entity(s.Conn)
	if e == nil {
		return
	}
	guild, target, ok := protocol.StandardParm2(payload)
	if !ok || guild <= 0 || guild >= 65536 || target < 0 || target >= 65536 {
		return
	}
	if e.Guild != uint16(guild) || e.GuildLevel != guildLeaderLevel {
		return
	}
	p := w.Persistence()
	guildID, targetID := uint16(guild), uint16(target)
	w.Go(s, func() func(*world.World, *world.Session) {
		err := p.SetGuildRelation(context.Background(), guildID, targetID, kind)
		return func(w *world.World, s *world.Session) {
			if err != nil {
				d.log.Warn("guild relation failed", "conn", s.Conn, "guild", guildID, "target", targetID, "kind", kind, "err", err)
				return
			}
			d.applyGuildRelation(guildID, targetID, kind)
			d.sendWarInfoToGuild(w, guildID)
		}
	})
}

func (d *Dispatcher) refreshGuildTag(w *world.World, id int) {
	e := w.Entity(id)
	if e == nil {
		return
	}
	body := protocol.EncodeCreateMobBody(d.createMobFrom(e, 0))
	w.ForEachInView(id, func(vs *world.Session, _ *world.Entity) {
		w.SendTo(vs, protocol.Header{Type: protocol.MsgCreateMob, ID: protocol.IDScene}, body)
	})
	if s := w.Session(id); s != nil && s.Mode == world.UserPlay {
		w.SendTo(s, protocol.Header{Type: protocol.MsgCreateMob, ID: protocol.IDScene}, body)
	}
}

func (d *Dispatcher) persistGuildMember(w *world.World, actor, member *world.Session, e *world.Entity) {
	if member == nil || e == nil {
		return
	}
	accountID, slot, name, guildID, level := member.AccountID, member.Slot, e.Name, e.Guild, e.GuildLevel
	p := w.Persistence()
	w.Go(actor, func() func(*world.World, *world.Session) {
		err := p.SetGuildMember(context.Background(), accountID, slot, name, guildID, level)
		return func(_ *world.World, _ *world.Session) {
			if err != nil {
				d.log.Warn("persist guild member failed", "account", accountID, "slot", slot, "guild", guildID, "err", err)
			}
		}
	})
}

func (d *Dispatcher) persistLeaveGuild(w *world.World, s *world.Session) {
	accountID, slot := s.AccountID, s.Slot
	p := w.Persistence()
	w.Go(s, func() func(*world.World, *world.Session) {
		err := p.LeaveGuild(context.Background(), accountID, slot)
		return func(_ *world.World, _ *world.Session) {
			if err != nil {
				d.log.Warn("persist leave guild failed", "account", accountID, "slot", slot, "err", err)
			}
		}
	})
}

func (d *Dispatcher) persistGuildZone(w *world.World, s *world.Session, z world.GuildZone) {
	p := w.Persistence()
	w.Go(s, func() func(*world.World, *world.Session) {
		err := p.SaveGuildZone(context.Background(), z)
		return func(_ *world.World, _ *world.Session) {
			if err != nil {
				d.log.Warn("persist guild zone failed", "zone", z.Zone, "err", err)
			}
		}
	})
}

func (d *Dispatcher) sendWarInfoToGuild(w *world.World, guildID uint16) {
	warTarget := int32(d.guildWars[guildID])
	allyTarget := int32(d.guildAllies[guildID])
	body := protocol.EncodeStandardParm3(warTarget, 0, allyTarget)
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if e.Guild == guildID {
			w.SendTo(s, protocol.Header{Type: protocol.MsgSendWarInfo, ID: protocol.IDScene}, body)
		}
	})
}

// deprivate handles _MSG_Deprivate (0x028C, MSG_STANDARDPARM: Parm=target
// conn), the client's guild-expel button (DoDeprivate, Server.cpp:8694). A
// leader (9) can expel anyone below them; a sub-leader (6..8) only plain
// members (<6). Any other rank above the target gets _NN_Deprivate.
// Not ported: clearing GuildInfo.Sub1..3 when a sub-leader is expelled —
// world.GuildInfo has no sub-leader slots yet.
func (d *Dispatcher) deprivate(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	e := w.Entity(s.Conn)
	parm, ok := protocol.StandardParm(payload)
	if e == nil || s.Mode != world.UserPlay || !ok {
		return
	}
	target := int(parm)
	ts, te := w.Session(target), w.Entity(target)
	if target <= 0 || target >= world.MaxUser || ts == nil || te == nil || ts.Mode != world.UserPlay {
		d.notify(w, s, NoticeNotConnected)
		return
	}
	if e.GuildLevel <= te.GuildLevel {
		d.sendClientMessage(w, s, "Uso restrito ao Mestre de Guilda.") // _NN_Only_Guild_Master_Can (144)
		return
	}
	if e.Guild != te.Guild {
		return
	}
	sub := e.GuildLevel
	if !(sub >= 6 && sub <= 8 && te.GuildLevel < 6 || sub == guildLeaderLevel) {
		d.sendClientMessage(w, s, "Usu\xe1rios n\xe3o possuem Medalha de Guilda.") // _NN_Deprivate (148)
		return
	}
	te.Guild = 0
	te.GuildLevel = 0
	d.refreshGuildTag(w, target)
	d.sendScore(w, ts, te)
	w.SaveCharacterAsync(ts)
	d.persistLeaveGuild(w, ts)
	d.sendClientMessage(w, ts, nnDisqualifiedByMaster)
	d.sendClientMessage(w, s, nnDisqualify)
	d.log.Info("guild deprivate", "conn", s.Conn, "target", te.Name, "guild", e.Guild)
}

// inheritGuildCitizen gives a guild member the guild's citizenship
// (ProcessDBMessage.cpp:781, applied on login; also on joining, by request).
// A guild with no recorded channel leaves the member's own citizenship alone.
func inheritGuildCitizen(w *world.World, e *world.Entity) {
	if e.Guild == 0 {
		return
	}
	if gi, ok := w.GuildInfo(e.Guild); ok && gi.Citizen != 0 {
		e.Citizen = gi.Citizen
	}
}
