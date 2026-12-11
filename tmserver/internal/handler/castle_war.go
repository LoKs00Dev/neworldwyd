package handler

import (
	"fmt"
	"strings"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Noatum castle war (Guerra de Castelos; GuildProcess, Server.cpp:6779-6837;
// FinishCastleWar :4779; altar in RegenMob :4818-4867). The legacy gates it on
// CastleServer, which its week formula never sets (ProcessSecMinTimer.cpp:2565);
// by the owner's decision it runs every Sunday at 21:00, server time.
const (
	castleWarDay  = time.Sunday
	castleWarHour = 21

	castleDoorGateMob = 15  // EF_KEYID of the doors guarded by a GATE mob
	itemCastleGateMob = 220 // Equip[0] of the GATE mob: killing it opens its door
	itemCastleSummon  = 219 // Equip[0] of the castle-war summons removed at the end
	altarChargeTicks  = 22  // CastleStatus > 22 RegenMob passes takes the altar
	regenMobTicks     = 8   // RegenMob runs every 8 s

	msgCastleWillOpen  = "Guerra de Castelos iniciar\xe1 em 5 minutos."            // _DN_Castle_will_be_open
	msgCastleOpened    = "Guerra de Castelos foi iniciada."                        // _DN_Castle_opened
	msgCastleWillClose = "Guerra de Castelos ser\xe1 finalizada em 5 minutos."     // _DN_Castle_will_be_closed
	msgCastleClosed    = "Guerra de Castelos foi finalizada."                      // _DN_Castle_closed
	msgAltarCharging   = "%s est\xe1 tentando conquistar o altar de Thor."         // _SN_S_is_charging_castle
	msgAltarCharged    = "%s conquistou o altar de Thor."                          // _SN_S_charge_castle
)

var (
	castleBox        = areaBox{1036, 1672, 1144, 1764}
	castleAltarX     = int16(1046)
	castleAltarY     = int16(1690)
	castleDoors      = [...]int{36, 37, 38, 39} // SetCastleDoor
	castleTowerGens  = [...]int{world.NoatumTower1, world.NoatumTower2, world.NoatumTower3}
	castleOpenSweeps = [...]areaBox{ // ClearAreaTeleport at the start, all to (1057,1742)
		{1129, 1705, 1129, 1709}, {1116, 1705, 1116, 1709}, {1094, 1688, 1094, 1692},
		{1087, 1609, 1087, 1713}, {1050, 1690, 1050, 1690}, {1046, 1690, 1047, 1691}, {1124, 1708, 1124, 1708},
	}
)

// castleWar is CastleState: 0 off, 1 announced, 2 open, 3 closing. Loop-only.
type castleWar struct{ state uint8 }

// tickCastleWar runs once per ProcessMinTimer pass.
func (d *Dispatcher) tickCastleWar(w *world.World) {
	now := d.now()
	if now.Weekday() != castleWarDay || now.Hour() != castleWarHour {
		return
	}
	minute := now.Minute()
	switch state := d.castleWar.state; {
	case state == 0 && minute < 5:
		d.enterCastleWarState(w, 1)
	case state == 1 && minute > 5 && minute < 10:
		d.enterCastleWarState(w, 2)
	case state == 2 && minute > 50:
		d.enterCastleWarState(w, 3)
	case state == 3 && minute > 55:
		d.enterCastleWarState(w, 0)
	}
}

// enterCastleWarState runs the legacy step that leads into state: 1 announce,
// 2 open, 3 closing notice, 0 end. The timer and /gm noatum share it.
func (d *Dispatcher) enterCastleWarState(w *world.World, state uint8) {
	switch state {
	case 1:
		d.castleWar.state = 1
		d.noticeAll(w, msgCastleWillOpen)
		d.sendCastleState(w)
	case 2:
		d.clearAreaGuild(w, castleBox, d.guildZones[guildNoatum].ChargeGuild)
		for _, box := range castleOpenSweeps {
			d.clearAreaTeleport(w, box, 1057, 1742)
		}
		d.setCastleDoors(w, world.StateLocked)
		for _, gen := range castleTowerGens {
			d.revealSpawned(w, w.GenerateMob(gen))
		}
		d.noticeAll(w, msgCastleOpened)
		d.castleWar.state = 2
	case 3:
		d.noticeAll(w, msgCastleWillClose)
		d.castleWar.state = 3
	case 0:
		d.noticeAll(w, msgCastleClosed)
		d.finishCastleWar(w)
	}
}

// castleWarUsage answers a bad /gm noatum.
const castleWarUsage = "uso: /gm noatum anunciar|abrir|fechar|fim"

// gmCastleWar is /gm noatum: jump the Noatum war to a step now, outside its
// Sunday window (the legacy "noatum" GM command, imple.cpp:473, only announced
// it). Without an argument it reports the current state.
func (d *Dispatcher) gmCastleWar(w *world.World, s *world.Session, rest string) {
	steps := map[string]uint8{"anunciar": 1, "abrir": 2, "fechar": 3, "fim": 0}
	arg := strings.ToLower(firstToken(rest))
	if arg != "" {
		state, ok := steps[arg]
		if !ok {
			d.sendClientMessage(w, s, castleWarUsage)
			return
		}
		d.enterCastleWarState(w, state)
	}
	d.sendClientMessage(w, s, fmt.Sprintf("Guerra de Noatum: estado %d (0 fora, 1 aviso, 2 aberta, 3 fechando)", d.castleWar.state))
}

// finishCastleWar is FinishCastleWar (Server.cpp:4779). The legacy also sends a
// SendClientSignal with the arguments swapped (type 0); that frame is skipped.
func (d *Dispatcher) finishCastleWar(w *world.World) {
	d.setCastleDoors(w, world.StateOpen)
	d.clearAreaGuild(w, castleBox, d.guildZones[guildNoatum].ChargeGuild)
	d.castleWar.state = 0
	d.sendCastleState(w)
	var summons []int
	w.ForEachMob(func(id int, e *world.Entity) {
		if mobFace(e) == itemCastleSummon {
			summons = append(summons, id)
		}
	})
	for _, id := range summons {
		w.RemoveGeneratorMob(id, 2)
	}
	d.clearArea(w, castleBox)
}

// sendCastleState tells every player the war state (signal 940, ESCENE_FIELD).
func (d *Dispatcher) sendCastleState(w *world.World) {
	w.ForEachPlaying(-1, func(s *world.Session, _ *world.Entity) { d.sendCastleStateTo(w, s) })
}

func (d *Dispatcher) sendCastleStateTo(w *world.World, s *world.Session) {
	w.SendTo(s, protocol.Header{Type: protocol.MsgSendCastleState, ID: protocol.IDScene},
		protocol.EncodeStandardParm(int32(d.castleWar.state)))
}

// setCastleDoors is SetCastleDoor (Server.cpp:6620): locking a key-15 door also
// puts a GATE mob on it.
func (d *Dispatcher) setCastleDoors(w *world.World, state int16) {
	for _, id := range castleDoors {
		gi := w.GroundItem(id)
		if gi == nil || !gi.Static || gi.State == state {
			continue
		}
		if state != world.StateOpen && d.itemAbility(gi.Item, efKeyID) == castleDoorGateMob && d.cfg.CastleGateMob != nil {
			if mob := w.SpawnMob(d.cfg.CastleGateMob, gi.X, gi.Y); mob >= world.MaxUser {
				d.revealSpawned(w, []int{mob})
			}
		}
		d.setGateState(w, gi, state)
	}
}

// castleGateKilled opens the door under a slain GATE mob during the war
// (MobKilled.cpp:1523-1550).
func (d *Dispatcher) castleGateKilled(w *world.World, mob *world.Entity) {
	if mobFace(mob) != itemCastleGateMob || d.castleWar.state == 0 {
		return
	}
	w.ForEachGroundItem(func(gi *world.GroundItem) {
		if gi.Static && gi.X == mob.X && gi.Y == mob.Y {
			d.setGateState(w, gi, world.StateOpen)
		}
	})
}

// chargeAltar is the altar block of RegenMob: a guild leader whose guild holds a
// city other than Noatum, standing on the altar while the war is open, takes
// Noatum after more than 22 passes. Loop-only, every regenMobTicks.
func (d *Dispatcher) chargeAltar(w *world.World, s *world.Session, e *world.Entity) {
	owner := d.guildZones[guildNoatum].ChargeGuild
	if d.castleWar.state <= 1 || e.X != castleAltarX || e.Y != castleAltarY || e.Guild == 0 || e.GuildLevel != 9 || e.Guild == owner {
		s.CastleStatus = 0
		return
	}
	cities := 0
	for i, z := range d.guildZones {
		if i != guildNoatum && z.ChargeGuild == e.Guild {
			cities++
		}
	}
	if cities == 0 {
		return
	}
	if s.CastleStatus == 0 {
		d.noticeAll(w, fmt.Sprintf(msgAltarCharging, e.Name))
	}
	body := protocol.EncodeStandardParm(1)
	w.ForEachInViewAt(e.X, e.Y, -1, func(vs *world.Session, _ *world.Entity) {
		w.SendTo(vs, protocol.Header{Type: protocol.MsgSendCastleState2, ID: uint16(s.Conn)}, body)
	})
	s.CastleStatus++
	if s.CastleStatus <= altarChargeTicks {
		return
	}
	d.noticeAll(w, fmt.Sprintf(msgAltarCharged, e.Name))
	z := &d.guildZones[guildNoatum]
	z.ChargeGuild, z.Clan = e.Guild, e.Clan
	d.saveGuildZones(w)
	d.finishCastleWar(w)
	// The new owner's leader gets the crown, everyone else loses it (Server.cpp:4865).
	w.ForEachPlaying(-1, func(ps *world.Session, pe *world.Entity) { d.clearCrown(w, ps, pe) })
}

// castleAltarDeath moves a player slain on the altar away during the war and
// skips the rest of the death (MobKilled.cpp:165-169).
func (d *Dispatcher) castleAltarDeath(w *world.World, s *world.Session, e *world.Entity) bool {
	if d.castleWar.state <= 1 || s == nil || e.X != castleAltarX || e.Y != castleAltarY {
		return false
	}
	d.doTeleport(w, s, 1066, 1717)
	return true
}

// castleWarMap reports the castle map tile (x>>7 == 8, y>>7 == 13) while the war
// runs: PvP there counts as war (MobKilled.cpp:3118, _MSG_Attack.cpp:1368).
func (d *Dispatcher) castleWarMap(x, y int16) bool {
	return d.castleWar.state != 0 && x>>7 == 8 && y>>7 == 13
}

// clearAreaGuild is ClearAreaGuild (Server.cpp:6362): everyone in box outside
// guild is revived if dead and recalled.
func (d *Dispatcher) clearAreaGuild(w *world.World, box areaBox, guild uint16) {
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if !box.contains(e.X, e.Y) || e.Guild == guild {
			return
		}
		if e.HP <= 0 {
			e.HP = 2
			d.sendScore(w, s, e)
		}
		d.recall(w, s, e)
	})
}
