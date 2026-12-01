package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// EF_VOLATILE 212 scrolls, one legacy block per sIndex.
const (
	volEscritura                = 212
	itemEscrituraPesadelo       = 5137
	itemValeCongelado           = 4149 // _MSG_UseItem.cpp:6134
	itemValeDeserto             = 3221 // _MSG_UseItem.cpp:6150
	itemFamaGuild               = 3220 // _MSG_UseItem.cpp:6166
	famaGuildBonus              = 100
	famaGuildCap          int32 = 2_000_000_000 // same ceiling as the tower-war prize
)

func (d *Dispatcher) useEscritura(w *world.World, s *world.Session, e *world.Entity, src int) {
	switch e.Carry[src].Index {
	case itemEscrituraPesadelo:
		d.useNightmareDeed(w, s, e, src)
	case itemValeCongelado:
		d.useValeScroll(w, s, e, src, 3895, 2878, "Bem vindo ao Vale Congelado")
	case itemValeDeserto:
		d.useValeScroll(w, s, e, src, 1090, 1766, "Bem vindo ao Vale do Deserto")
	case itemFamaGuild:
		d.useFamaGuild(w, s, e, src)
	default:
		d.rejectUnimplementedConsumable(w, s, e, src)
	}
}

// useValeScroll teleports to a 3x3 spread around (x, y) with no location or
// state checks, exactly like the legacy block.
func (d *Dispatcher) useValeScroll(w *world.World, s *world.Session, e *world.Entity, src int, x, y int16, msg string) {
	tx := x + int16(w.Rand().Intn(3))
	ty := y + int16(w.Rand().Intn(3))
	d.doTeleport(w, s, tx, ty)
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	d.sendClientMessage(w, s, msg)
	d.log.Info("useitem vale scroll", "conn", s.Conn, "name", e.Name, "x", tx, "y", ty)
}

// useFamaGuild adds 100 fame to the leader's guild. The legacy refusal skips
// SendItem; here the slot is resent so the client does not drop the scroll.
// Fame lives in world.GuildInfo, in memory like the tower-war prize.
func (d *Dispatcher) useFamaGuild(w *world.World, s *world.Session, e *world.Entity, src int) {
	if e.Guild == 0 || e.GuildLevel != guildLeaderLevel {
		d.sendClientMessage(w, s, "Uso permitido somente ao l\xedder da Guild")
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
		return
	}
	info, _ := w.GuildInfo(e.Guild)
	fame := info.Fame + famaGuildBonus
	if info.Fame > famaGuildCap-famaGuildBonus {
		fame = famaGuildCap
	}
	w.SetGuildFame(e.Guild, fame)
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	d.sendClientMessage(w, s, fmt.Sprintf("Foi adicionado 100 de fama para sua Guild. ID [%d] Fama Atual [%d]", e.Guild, fame))
	d.log.Info("useitem guild fame", "conn", s.Conn, "name", e.Name, "guild", e.Guild, "fame", fame)
}

// Pergaminho de Guilda (EF_VOLATILE 17, _MSG_UseItem.cpp:1688): an item marked
// with a guild (EF_HWORDGUILD/EF_LWORDGUILD) opens that guild's board on the
// client. Nothing is consumed.
const (
	volGuildBoard = 17
	efHWordGuild  = 56
	efLWordGuild  = 57
	// shortcut: GUILDBOARD is gameconfig.txt "guildboard" (0 in the shipped
	// file) and is not parsed yet; read it from config if anyone tunes it.
	guildBoardParm = 0
)

// itemGuild is BASE_GetGuild (Basedef.cpp:4863): hword*256 + lword, each from
// the first effect slot carrying it.
func itemGuild(it world.Item) int32 {
	var hword, lword int32
	for _, ef := range it.Effects {
		if ef.Effect == efHWordGuild {
			hword = int32(ef.Value)
			break
		}
	}
	for _, ef := range it.Effects {
		if ef.Effect == efLWordGuild {
			lword = int32(ef.Value)
			break
		}
	}
	return hword*256 + lword
}

func (d *Dispatcher) useGuildBoard(w *world.World, s *world.Session, e *world.Entity, src int) {
	if g := itemGuild(e.Carry[src]); g > 0 {
		w.SendTo(s, protocol.Header{Type: protocol.MsgGuildBoard, ID: protocol.IDScene},
			protocol.EncodeStandardParm2(g, guildBoardParm))
	}
	// The legacy returns without SendItem; resend so a client that removed the
	// scroll optimistically gets it back.
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
}
