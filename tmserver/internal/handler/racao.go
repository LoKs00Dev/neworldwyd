package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Rações (_MSG_UseItem.cpp:1477-1562): EF_VOLATILE 15 feeds the mount in
// Equip[14] (+5000 HP, +2 feed) when the ration matches its species.
const (
	volRacao = 15

	adultMountLo     = 2360 // 2360..2389: adult mounts (ProcessAdultMount)
	racaoHPGain      = 5000
	racaoHPMax       = 30000
	racaoFeedGain    = 2
	racaoFeedMax     = 100
	racaoPremiumBase = 3367 // the (P) rations 3368.. map like 2420..
	racaoBase        = 2420
	racaoSound       = 270 // SendClientSignalParm(conn, ESCENE_FIELD, _MSG_SoundEffect, 270)

	adultMountSummonBase = 10 // mSummon.Mob[midx + 10] (Server.cpp:4724)
)

const msgMountNotMatch = "N\xe3o corresponde \xe0 montaria." // _NN_Mount_Not_Match (256)

// racaoMountKind maps a mount to the ration species it eats
// (_MSG_UseItem.cpp:1496-1517): several mounts share one ration.
func racaoMountKind(mountIndex int16) int {
	m := int(mountIndex-babyMountLo) % 30
	switch {
	case m >= 6 && m <= 15 || m == 27:
		return 6
	case m == 19:
		return 7
	case m == 20:
		return 8
	case m == 21 || m == 22 || m == 23 || m == 28:
		return 9
	case m == 24 || m == 25 || m == 26:
		return 10
	case m == 29:
		return 19
	}
	return m
}

// racaoKind is the species a ration feeds (_MSG_UseItem.cpp:1519-1521).
func racaoKind(itemIndex int16) int {
	id := int(itemIndex) - racaoBase
	if itemIndex >= racaoPremiumBase {
		id = int(itemIndex) - racaoPremiumBase
	}
	return id % 30
}

func setMountHP(it *world.Item, hp int16) {
	v := uint16(hp)
	it.Effects[0].Effect, it.Effects[0].Value = uint8(v), uint8(v>>8)
}

// useRacao ports the case. Every refusal resends the ration slot, which the
// client removed optimistically.
func (d *Dispatcher) useRacao(w *world.World, s *world.Session, e *world.Entity, body protocol.MsgUseItemBody, src int) {
	resend := func() { d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src]) }
	if body.DestType != world.ItemPlaceEquip || body.DestPos != mountEquipSlot {
		resend()
		return
	}
	mount := &e.Equip[mountEquipSlot]
	if mount.Index < babyMountLo || mount.Index >= babyMountGrowthHi {
		resend()
		return
	}
	kind := racaoMountKind(mount.Index)
	if kind != racaoKind(e.Carry[src].Index) {
		d.sendClientMessage(w, s, msgMountNotMatch)
		resend()
		d.log.Info("useitem racao", "conn", s.Conn, "mount", kind, "match", false)
		return
	}
	if mountHP(*mount) <= 0 { // a dead mount needs the Mount Master first
		resend()
		return
	}
	setMountHP(mount, int16(min(int(mountHP(*mount))+racaoHPGain, racaoHPMax)))
	mount.Effects[2].Effect = uint8(min(int(mount.Effects[2].Effect)+racaoFeedGain, racaoFeedMax))
	// MountProcess(conn, 0) for a baby mount returns at once (NULL → IsEqual 1,
	// Server.cpp:4637-4644), so only ProcessAdultMount below has an effect.
	if mount.Index >= adultMountLo {
		d.processAdultMount(w, s, e, 0)
	}
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	w.SendTo(s, protocol.Header{Type: protocol.MsgSoundEffect, ID: protocol.IDScene}, protocol.EncodeStandardParm(racaoSound))
	d.sendSlot(w, s, world.ItemPlaceEquip, mountEquipSlot, *mount)
	d.log.Info("useitem racao", "conn", s.Conn, "mount", kind, "hp", mountHP(*mount), "feed", mount.Effects[2].Effect)
}
