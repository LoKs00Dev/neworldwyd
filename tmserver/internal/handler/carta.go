package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Carta de Duelo (secret room): EF_VOLATILE 20 on items 3171 (M), 3172 (N) and
// 1731 (A). Used at the Tor altar it sends the party into a four-room dungeon
// (_MSG_UseItem.cpp:2873-2972); the last kill of each room, or the 4-second
// timer running out, moves everyone on (MobKilled.cpp:1890-2060,
// ProcessSecMinTimer.cpp:1597-1635). One run at a time, server-wide (the
// legacy CartaTime/CartaSala globals).
const (
	volCartaDuelo = 20
	cartaItemBase = 3171 // 3171 → M (0), 3172 → N (1), anything else → A

	cartaAltarX, cartaAltarY = 261, 422 // TargetX/4, TargetY/4
	cartaRoomTime            = 60       // CartaTime units, each 2 seconds
	cartaEndTime             = 3        // after the last room's last kill

	cartaMapX, cartaMapY = 6, 28 // MapaMulticast(6, 28): the 128-cell map tile
)
const (
	msgOnlyAtTorAltar    = "Voc\xea deve utilizar isto no Altar de Thor."           // _NN_Only_at_tor_alter (296)
	msgSomeoneIsOnQuest2 = "Outros jogadores j\xe1 est\xe3o realizando esta quest." // _NN_Someone_is_on_quest (295)
)

// cartaPos is CartaPos (Server.cpp:432): the entry point of each room.
var cartaPos = [4][2]int16{{786, 3688}, {843, 3688}, {843, 3632}, {786, 3640}}

var (
	cartaQuestArea = areaBox{774, 3593, 892, 3702} // GetUserInArea before a run
	cartaMobArea   = areaBox{767, 3582, 896, 3711} // DeleteMob sweep, exclusive upper bounds
	cartaLastRoom  = areaBox{776, 3595, 834, 3648} // ClearArea at the end
	cartaRoomBoxes = [3]areaBox{                   // ClearAreaTeleport of rooms 1..3
		{778, 3652, 832, 3698},
		{836, 3652, 890, 3698},
		{834, 3595, 889, 3645},
	}
)

// cartaGenBase is SECRET_ROOM_{M,N,A}_INITIAL (Basedef.h:374-414): each card
// owns ten generators, two per room for rooms 1..3 and four for room 4, the
// last two of which are its bosses.
var cartaGenBase = [3]int{2405, 2395, 2415}

// cartaState is the legacy CartaTime/CartaSala pair.
type cartaState struct {
	time int
	room int
}

func cartaKind(index int16) int {
	if k := int(index) - cartaItemBase; k == 0 || k == 1 {
		return k
	}
	return 2
}

// MapaMulticast: SendFunc.cpp:1794-1806.
// sendCartaTime is the MapaMulticast(6, 28) of _MSG_StartTime.
func (d *Dispatcher) sendCartaTime(w *world.World) {
	body := protocol.EncodeStandardParm(int32(d.carta.time * 2))
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if int(e.X)/128 == cartaMapX && int(e.Y)/128 == cartaMapY {
			w.SendTo(s, protocol.Header{Type: protocol.MsgStartTime, ID: protocol.IDScene}, body)
		}
	})
}

// clearAreaTeleport ports ClearAreaTeleport (Server.cpp:6388): every player in
// box, dead ones raised to 1 HP, is moved to (x, y).
func (d *Dispatcher) clearAreaTeleport(w *world.World, box areaBox, x, y int16) {
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if !box.contains(e.X, e.Y) {
			return
		}
		if e.HP <= 0 {
			e.HP = 1
			setReqHp(s, e)
			d.sendScore(w, s, e)
		}
		d.doTeleport(w, s, x, y)
	})
}

func (d *Dispatcher) useCartaDuelo(w *world.World, s *world.Session, e *world.Entity, src int) {
	refuse := func(msg string) {
		d.sendClientMessage(w, s, msg)
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	}
	if int(e.X)/4 != cartaAltarX || int(e.Y)/4 != cartaAltarY {
		refuse(msgOnlyAtTorAltar)
		return
	}
	if e.Leader > 0 {
		refuse(msgRuneQuestLeader) // _NN_Party_Leader_Only
		return
	}
	busy := false
	w.ForEachPlaying(-1, func(_ *world.Session, p *world.Entity) {
		busy = busy || cartaQuestArea.contains(p.X, p.Y)
	})
	if busy {
		refuse(msgSomeoneIsOnQuest2)
		return
	}
	// Not in the legacy: a partially installed content pack must not eat the
	// card and strand the party in empty rooms (same guard as the water rooms).
	base := cartaGenBase[cartaKind(e.Carry[src].Index)]
	for gen := base; gen <= base+8; gen++ {
		if g := w.GeneratorAt(gen); g == nil || len(g.LeaderTmpl) != 816 || g.MaxNumMob <= 0 {
			refuse("N\xe3o foi poss\xedvel iniciar a sala.")
			return
		}
	}

	d.carta = cartaState{time: cartaRoomTime, room: 1}
	for _, member := range waterParty(w, e) {
		d.doTeleport(w, member, cartaPos[0][0], cartaPos[0][1])
		w.SendTo(member, protocol.Header{Type: protocol.MsgStartTime, ID: protocol.IDScene},
			protocol.EncodeStandardParm(int32(cartaRoomTime*2)))
	}
	var stale []int
	w.ForEachMob(func(id int, m *world.Entity) {
		if cartaMobArea.containsExclusive(m.X, m.Y) {
			stale = append(stale, id)
		}
	})
	for _, id := range stale {
		w.DespawnMob(id, 3)
	}
	var spawned []int
	for gen := base; gen <= base+7; gen++ { // SECRET_ROOM_x_INITIAL..END
		spawned = append(spawned, w.GenerateMob(gen)...)
		spawned = append(spawned, w.GenerateMob(gen)...)
	}
	// GenerateMob(BOSS_INITIAL + rand()%1): always the first boss, but the
	// draw is kept for RNG parity.
	spawned = append(spawned, w.GenerateMob(base+8+w.Rand().Intn(1))...)
	d.revealSpawned(w, spawned)
	consumeOneItem(&e.Carry[src])
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	d.log.Info("useitem secretroom ticket", "conn", s.Conn, "kind", cartaKind(e.Carry[src].Index), "mobs", len(spawned))
}

// cartaRoomOf maps a generator to its card's room 1..4 (0 when it is not a
// secret-room generator) and the generators of that room.
func cartaRoomOf(gen int) (room, first, last int) {
	for _, base := range cartaGenBase {
		off := gen - base
		switch {
		case off < 0 || off > 9:
			continue
		case off < 6:
			room = off/2 + 1
			first = base + (room-1)*2
			return room, first, first + 1
		default:
			return 4, base + 6, base + 9
		}
	}
	return 0, 0, 0
}

// cartaMobKilled is the MobKilled.cpp block: the last mob of room 1..3 (the
// generators' CurrentNumMob still counts it) moves the party to the next room
// with a fresh minute; the last of room 4 ends the run three ticks later.
func (d *Dispatcher) cartaMobKilled(w *world.World, mob *world.Entity) {
	room, first, last := cartaRoomOf(int(mob.GenIndex))
	if room == 0 {
		return
	}
	alive := 0
	for gen := first; gen <= last; gen++ {
		if g := w.GeneratorAt(gen); g != nil {
			alive += g.CurrentNumMob
		}
	}
	if alive != 1 {
		return
	}
	if room == 4 {
		d.carta = cartaState{time: cartaEndTime, room: 4}
		return
	}
	d.carta.time = cartaRoomTime
	d.clearAreaTeleport(w, cartaRoomBoxes[room-1], cartaPos[room][0], cartaPos[room][1])
	d.carta.room++
	d.sendCartaTime(w)
}

// cartaCounterBoxes are the "mobs left" rectangles of rooms 1..4
// (ProcessSecMinTimer.cpp:526-533); they differ from the teleport boxes.
var cartaCounterBoxes = [4]areaBox{
	{778, 3651, 832, 3699},
	{836, 3651, 890, 3699},
	{832, 3594, 890, 3644},
	{780, 3594, 832, 3645},
}

// cartaRoomMobs counts the live mobs of one room across the three cards.
func cartaRoomMobs(w *world.World, room int) (alive int) {
	first, last := (room-1)*2, (room-1)*2+1
	if room == 4 {
		last = 9
	}
	for _, base := range cartaGenBase {
		for off := first; off <= last; off++ {
			if g := w.GeneratorAt(base + off); g != nil {
				alive += g.CurrentNumMob
			}
		}
	}
	return alive
}

func (d *Dispatcher) sendCartaMobLeft(w *world.World) {
	for i, box := range cartaCounterBoxes {
		body := protocol.EncodeStandardParm(int32(cartaRoomMobs(w, i+1)))
		w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
			if box.containsExclusive(e.X, e.Y) {
				w.SendTo(s, protocol.Header{Type: protocol.MsgMobLeft, ID: protocol.IDScene}, body)
			}
		})
	}
}

// tickCarta is the ProcessSecMinTimer block, every two seconds like the water
// rooms: a room whose minute runs out moves on anyway, and room 4 ends the run.
func (d *Dispatcher) tickCarta(w *world.World) {
	if d.tickCount%runeQuestCoelhoPeriod == 0 { // the same SecCounter%12 beat
		d.sendCartaMobLeft(w)
	}
	if d.tickCount%secCounter4Ticks != 0 {
		return
	}
	if d.carta.time > 1 {
		d.carta.time--
	}
	if d.carta.time != 1 {
		return
	}
	d.carta.time = cartaRoomTime
	if r := d.carta.room; r >= 1 && r <= 3 {
		d.clearAreaTeleport(w, cartaRoomBoxes[r-1], cartaPos[r][0], cartaPos[r][1])
	}
	if d.carta.room == 4 {
		d.clearArea(w, cartaLastRoom)
		d.carta = cartaState{}
		d.log.Info("etc clear secretroom")
	} else {
		d.carta.room++
	}
	d.sendCartaTime(w)
}
