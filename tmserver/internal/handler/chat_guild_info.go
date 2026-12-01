package handler

import (
	"fmt"
	"sort"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Language.txt texts of SendGuildList and /snd (Windows-1252 bytes).
const (
	nnNoGuildMembers = "N\xe3o h\xe1 membros da guilda conectados no jogo."             // _NN_No_Guild_Members (162)
	snYouAreAtWar    = "Agora voc\xea est\xe1 em guerra com a Guilda %s."               // _SN_Your_are_at_war (218)
	snWarToS         = "Agora %s declarou guerra."                                      // _SN_War_to_S (219)
	snWarFromS       = "Voc\xea aceitou a declara\xe7\xe3o de guerra da Guilda %s."     // _SN_War_from_S (220)
	snAllyToS        = "Sua guilda reconheceu Guilda %s como aliada."                   // _SN_Ally_to_S (283)
	snAllyFromS      = "Sua guilda est\xe1 sendo reconhecida como aliada da Guilda %s." // _SN_Ally_from_S (284)
	nnSndMessage     = "Mensagem:"                                                      // _NN_SND_MESSAGE (385)
	guildListChunk   = 70                                                               // SendGuildList max_size
	sndMaxLen        = 95                                                               // pMob.Snd[96]
)

// sendGuildList is /guild (SendGuildList, SendFunc.cpp:1367-1475): the online
// members' names in ~70-byte chunks, then the guild's war and alliance lines.
func (d *Dispatcher) sendGuildList(w *world.World, s *world.Session) {
	e := w.Entity(s.Conn)
	if e == nil || e.Guild == 0 {
		return
	}
	guild := e.Guild
	line, members := "", 0
	w.ForEachPlaying(-1, func(_ *world.Session, me *world.Entity) {
		if me.Guild != guild {
			return
		}
		members++
		if len(line) >= guildListChunk {
			d.sendClientMessage(w, s, line)
			line = ""
		}
		line += me.Name + " "
	})
	if line != "" {
		d.sendClientMessage(w, s, line)
	}
	if members == 0 {
		d.sendClientMessage(w, s, nnNoGuildMembers)
	}
	foundWar := uint16(0)
	if war := d.guildWars[guild]; war != 0 {
		if d.guildWars[war] == guild {
			d.sendClientMessage(w, s, fmt.Sprintf(snYouAreAtWar, d.guildDisplayName(w, war)))
			foundWar = war
		} else {
			d.sendClientMessage(w, s, fmt.Sprintf(snWarToS, d.guildDisplayName(w, war)))
		}
	}
	for _, g := range guildsTargeting(d.guildWars, guild) {
		if g != foundWar {
			d.sendClientMessage(w, s, fmt.Sprintf(snWarFromS, d.guildDisplayName(w, g)))
		}
	}
	if ally := d.guildAllies[guild]; ally != 0 {
		d.sendClientMessage(w, s, fmt.Sprintf(snAllyToS, d.guildDisplayName(w, ally)))
	}
	for _, g := range guildsTargeting(d.guildAllies, guild) {
		d.sendClientMessage(w, s, fmt.Sprintf(snAllyFromS, d.guildDisplayName(w, g)))
	}
}

// guildsTargeting lists, in id order like the legacy 1..65535 scan, the guilds
// whose directed relation points at target.
func guildsTargeting(rel map[uint16]uint16, target uint16) []uint16 {
	var out []uint16
	for g, t := range rel {
		if t == target && g != target {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// guildDisplayName is BASE_GetGuildName: the registered name, else the id.
func (d *Dispatcher) guildDisplayName(w *world.World, id uint16) string {
	if gi, ok := w.GuildInfo(id); ok && gi.Name != "" {
		return gi.Name
	}
	return fmt.Sprint(id)
}

// setSnd is /snd (:591-600): stores the away message shown to whoever checks
// this player (showNick) and echoes it.
func (d *Dispatcher) setSnd(w *world.World, s *world.Session, text string) {
	e := w.Entity(s.Conn)
	if e == nil {
		return
	}
	if len(text) > sndMaxLen {
		text = text[:sndMaxLen]
	}
	e.Snd = text
	d.sendClientMessage(w, s, nnSndMessage+" "+e.Snd)
}

// nnOnlyNamedGuild is _NN_Only_Named_Guild (173).
const nnOnlyNamedGuild = "Dispon\xedvel somente para guildas com nomes."

// endGuildRelation is /fimguerra and /fimirma (_MSG_MessageWhisper.cpp:1217-1329):
// the legacy sends _MSG_War / _MSG_GuildAlly with target 0 to the DB, which
// clears the relation. Gates: in a guild with a rank, wearing a cape, and the
// guild has a registered name. guildRelay then enforces the leader rank, like
// the client-driven _MSG_War / _MSG_GuildAlly.
func (d *Dispatcher) endGuildRelation(w *world.World, s *world.Session, kind world.GuildRelationKind) {
	e := w.Entity(s.Conn)
	if e == nil || e.Guild == 0 || e.GuildLevel == 0 || e.Equip[capeEquipSlot].Empty() {
		return
	}
	if gi, ok := w.GuildInfo(e.Guild); !ok || gi.Name == "" {
		d.sendClientMessage(w, s, nnOnlyNamedGuild)
		return
	}
	d.guildRelay(w, s, protocol.EncodeStandardParm2(int32(e.Guild), 0), kind)
}
