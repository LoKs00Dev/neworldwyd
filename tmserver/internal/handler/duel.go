package handler

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Legacy arena geometry (Server.cpp:720-745): the two spawn points, the
// bounding box ProcessRanking polls for liveness and the closing-wall damage,
// and the post-duel exit point (ClearAreaTeleport's sweep target,
// Server.cpp:8988). DoTeleport takes no map argument and neither do our
// Session/Entity types — this is a single global map space, so there is no map
// ambiguity to resolve for these coordinates.
const (
	duelSpawn1X, duelSpawn1Y int16 = 147, 4044 // requester (legacy Ranking1X/Y)
	duelSpawn2X, duelSpawn2Y int16 = 189, 4044 // accepter (legacy Ranking2X/Y)
	duelBoxX1, duelBoxY1     int16 = 142, 4007 // legacy kRanking1X/Y
	duelBoxX2, duelBoxY2     int16 = 195, 4082 // legacy kRanking2X/Y
	duelExitX, duelExitY     int16 = 2572, 1752
)

// duelWatchBox is the spectator area beside the exit point (legacy cRanking1X/Y..
// cRanking2X/Y, Server.cpp:737-740): ProcessRanking announces the result there
// as well as inside the arena.
var duelWatchBox = duelBox{2564, 1688, 2579, 1714}

var duelArenaBox = duelBox{duelBoxX1, duelBoxY1, duelBoxX2, duelBoxY2}

// duelInviteTimeout is how long a pending duel invite lives before it auto-
// clears. The legacy _MSG_ReqRanking.cpp has no explicit decline opcode, so a
// timeout is how "recusado" is modeled (same placeholder class as
// pkGuiltyDuration). UNVERIFIED exact figure. A var (not const) so tests can
// shrink it instead of sleeping through the real production duration.
var duelInviteTimeout = 30 * time.Second

// duelTicks is the arena countdown (legacy DoRanking duelTime / RankingTime =
// 121). ProcessRanking decrements it once per call, and it is called on
// SecCounter%4 of the 500ms timer (ProcessSecMinTimer.cpp:1573) — every 2s, so a
// duel lasts about 242s and the client clock gets StartTime 2*121-2 = 240. A var
// (not const, mirrors duelInviteTimeout) so tests can shrink it instead of
// waiting out the real countdown.
var duelTicks = 121

// duelStepTicks is how many 1s world ticks make one ProcessRanking call.
const duelStepTicks = 2

// duelCheckEvery is the liveness-scan stride: ProcessRanking only counts the
// combatants when RankingTime%5 == 0, so a kill or an exit ends the duel on the
// next multiple of 5 steps (up to 10s later), not at once.
const duelCheckEvery = 5

// DuelParm values of an invite (_MSG_ReqRanking.cpp / DoRanking). 0 is 1v1.
const (
	duelGuild5      = 1
	duelGuild10     = 2
	duelGuild100    = 3
	duelAccept      = 4
	guildDuelTicks  = 301 // DoRanking's guild duelTime
	guildDuelSummon = 100 // SummonGuild maxsummon of the 100v100
	// guildDuelVillage is the village SummonGuild pulls the 100v100 from.
	guildDuelVillage = 3
)

// duelArena is the server-wide active duel (legacy RankingProgress/Ranking1/
// Ranking2/RankingTime, Server.cpp — process-wide globals, not per-pair: only
// one duel occupies the arena at a time, matching there being exactly one
// arena). A guild battle sets guild1/guild2 and leaves player1/player2 zero.
type duelArena struct {
	active bool
	// guild1 is the accepter's guild (legacy Ranking1), guild2 the requester's.
	guild1, guild2 uint16
	player1        int // requester conn (DoRanking's "enemy" arg, Server.cpp:9006-9007)
	player2        int // accepter conn (DoRanking's "conn" arg)
	ticksLeft      int
	// subTicks counts 1s world ticks toward the next ProcessRanking step.
	subTicks int
	// name1/name2 are snapshotted at startDuel, not re-read from the entity at
	// conclusion time: a disconnect (removeSession) removes the entity from the
	// registry before the arena sweep notices, which would otherwise silently
	// drop RecordDuelResult for exactly the "opponent quit mid-duel" case.
	name1, name2 string
	// who1/who2 are the DB identity of each side (snapshotted with the names):
	// an Arch shares its Mortal twin's name, so the name alone is ambiguous.
	who1, who2 world.Duelist
}

// dueling reports whether a and b are opponents in the active duel: the two 1v1
// participants, or members of the two battling guilds who are both inside the
// arena. Used by combat.go to bypass the PKMode gate and skip the chaotic
// PK-nick stamp for hits landed between them.
func (d *Dispatcher) dueling(w *world.World, a, b int) bool {
	if !d.duel.active {
		return false
	}
	if d.duel.guild1 != 0 {
		ga, gb := d.arenaGuild(w, a), d.arenaGuild(w, b)
		return ga != 0 && gb != 0 && ga != gb
	}
	return (d.duel.player1 == a && d.duel.player2 == b) || (d.duel.player1 == b && d.duel.player2 == a)
}

// arenaGuild is conn's guild when it is one of the two battling guilds and the
// player stands inside the arena, else 0.
func (d *Dispatcher) arenaGuild(w *world.World, conn int) uint16 {
	if !world.IsPlayer(conn) {
		return 0
	}
	e := w.Entity(conn)
	if e == nil || e.Guild != d.duel.guild1 && e.Guild != d.duel.guild2 || !duelArenaBox.contains(e.X, e.Y) {
		return 0
	}
	return e.Guild
}

// reqRanking handles _MSG_ReqRanking (0x039F): duel request/accept
// (Exec_MSG_ReqRanking, Source/Code/TMSrv/_MSG_ReqRanking.cpp, full file). Parm1
// is the target conn (request) or the original requester's conn (accept); Parm2
// (DuelParm) is 0 for a 1v1 request, 1/2/3 for a 5v5/10v10/100v100 guild battle
// and 4 for an accept.
func (d *Dispatcher) reqRanking(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	if s.Mode != world.UserPlay {
		return
	}
	e := w.Entity(s.Conn)
	if e == nil || e.HP <= 0 {
		return
	}
	parm1, duelParm, ok := protocol.StandardParm2(payload)
	if !ok || duelParm < 0 || duelParm > 4 || parm1 <= 0 || int(parm1) >= world.MaxUser {
		return
	}
	target := int(parm1)
	// The whisper block is checked before the request/accept split, so it
	// covers both (_MSG_ReqRanking.cpp:31-35).
	if other := w.Session(target); other != nil && other.Whisper {
		d.sendClientMessage(w, s, denyWhisper)
		return
	}

	if duelParm != duelAccept {
		d.reqRankingRequest(w, s, target, duelParm)
		return
	}
	d.reqRankingAccept(w, s, target)
}

// reqRankingRequest ports the DuelParm != 4 branch: register the pending
// invite and forward it to the target.
func (d *Dispatcher) reqRankingRequest(w *world.World, s *world.Session, target int, duelParm int32) {
	other := w.Session(target)
	te := w.Entity(target)
	if other == nil || other.Mode != world.UserPlay || te == nil || te.HP <= 0 {
		return
	}
	// 5v5 and 10v10 invites need both sides ranked in a guild; the legacy drops
	// the packet without a word (_MSG_ReqRanking.cpp:39).
	if duelParm == duelGuild5 || duelParm == duelGuild10 {
		if e := w.Entity(s.Conn); e == nil || e.GuildLevel == 0 || te.GuildLevel == 0 {
			return
		}
	}
	// No position check: the legacy request works anywhere, cities included
	// (issue #424).
	s.DuelType = duelParm
	s.DuelTarget = target
	s.DuelTargetExpiry = time.Now().Add(duelInviteTimeout).Unix()
	// Forward the invite: Parm1 = the requester's own conn (so the target's
	// accept can echo it back as tDuel, matching m->Parm1 = conn in the
	// original), Parm2 = the request type.
	w.SendTo(other, protocol.Header{Type: protocol.MsgReqRanking, ID: uint16(target)}, protocol.EncodeStandardParm2(int32(s.Conn), duelParm))
}

// reqRankingAccept ports the DuelParm == 4 branch: validate reciprocity
// (pUser[tDuel].RankingTarget == conn) and start the duel.
func (d *Dispatcher) reqRankingAccept(w *world.World, s *world.Session, requester int) {
	reqSess := w.Session(requester)
	reqEnt := w.Entity(requester)
	if reqSess == nil || reqSess.Mode != world.UserPlay || reqEnt == nil || reqEnt.HP <= 0 {
		return
	}
	if reqSess.DuelTarget != s.Conn {
		d.log.Debug("ReqRanking accept without a matching invite", "conn", s.Conn, "requester", requester)
		return
	}
	if d.duel.active {
		d.sendClientMessage(w, s, battleInProgress)
		d.sendClientMessage(w, reqSess, battleInProgress)
		return
	}
	reqSess.DuelTarget = 0
	if reqSess.DuelType != 0 {
		d.startGuildDuel(w, requester, s.Conn, reqSess.DuelType)
		return
	}
	d.startDuel(w, requester, s.Conn)
}

// startGuildDuel ports DoRanking's guild branch (Server.cpp:9020-9100). Without
// two distinct guilds nothing happens.
func (d *Dispatcher) startGuildDuel(w *world.World, requester, accepter int, duelType int32) {
	re, ae := w.Entity(requester), w.Entity(accepter)
	if re == nil || ae == nil || re.Guild == 0 || ae.Guild == 0 || re.Guild == ae.Guild {
		return
	}
	g1, _ := w.GuildInfo(ae.Guild)
	g2, _ := w.GuildInfo(re.Guild)
	d.duel = duelArena{
		active: true, guild1: ae.Guild, guild2: re.Guild, ticksLeft: guildDuelTicks,
		name1: g1.Name, name2: g2.Name,
	}
	if duelType == duelGuild100 {
		// Legacy quirk: both guilds are summoned to the first spawn.
		d.summonGuildDuel(w, d.duel.guild1)
		d.summonGuildDuel(w, d.duel.guild2)
		return
	}
	quota := 5
	if duelType == duelGuild10 {
		quota = 10
	}
	d.enlistGuildDuel(w, quota)
}

// summonGuildDuel is SummonGuild(guild, Ranking1X, Ranking1Y, 100, 3): members
// standing in village 3 are pulled into the arena, the landing cell shifting
// after the 30th and 45th.
func (d *Dispatcher) summonGuildDuel(w *world.World, guild uint16) {
	var members []*world.Session
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if e.Guild == guild && len(members) < guildDuelSummon && world.Village(e.X, e.Y) == guildDuelVillage {
			members = append(members, s)
		}
	})
	x, y := duelSpawn1X, duelSpawn1Y
	for i, s := range members {
		d.teleportNear(w, s, x, y)
		switch i + 1 {
		case 30:
			x, y = x+1, y+1
		case 45:
			x, y = x-2, y-2
		}
	}
}

// enlistGuildDuel takes up to quota players of each guild waiting in the watch
// box, scanned row by row like the legacy grid. Legacy quirk kept: once a side
// is full, only the first player of each following row is still looked at.
func (d *Dispatcher) enlistGuildDuel(w *world.World, quota int) {
	type waiting struct {
		s     *world.Session
		x, y  int16
		guild uint16
	}
	var list []waiting
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if duelWatchBox.contains(e.X, e.Y) {
			list = append(list, waiting{s, e.X, e.Y, e.Guild})
		}
	})
	slices.SortFunc(list, func(a, b waiting) int {
		return cmp.Or(cmp.Compare(a.y, b.y), cmp.Compare(a.x, b.x))
	})
	left1, left2, skipRow := quota, quota, int16(-1)
	// The legacy sends _NN_Battle_Started here without filling its two %s.
	started := fmt.Sprintf(battleStarted, d.duel.name1, d.duel.name2)
	parm := protocol.EncodeStandardParm(int32(duelStepTicks*guildDuelTicks - 2))
	enter := func(s *world.Session, x, y int16) {
		d.teleportNear(w, s, x, y)
		d.sendClientMessage(w, s, started)
		w.SendTo(s, protocol.Header{Type: protocol.MsgStartTime, ID: protocol.IDScene}, parm)
	}
	for _, p := range list {
		if p.y == skipRow {
			continue
		}
		switch {
		case p.guild == d.duel.guild1 && left1 > 0:
			left1--
			enter(p.s, duelSpawn1X, duelSpawn1Y)
		case p.guild == d.duel.guild2 && left2 > 0:
			left2--
			enter(p.s, duelSpawn2X, duelSpawn2Y)
		}
		if left1 <= 0 || left2 <= 0 {
			skipRow = p.y
		}
	}
}

// teleportNear moves s to (x,y) or the nearest free cell (DoTeleport's
// GetEmptyMobGrid).
func (d *Dispatcher) teleportNear(w *world.World, s *world.Session, x, y int16) {
	if fx, fy, ok := d.freeCellAtOrNear(w, x, y); ok {
		d.doTeleport(w, s, fx, fy)
	}
}

// startDuel ports DoRanking's 1v1 branch (Server.cpp:8997-9019): teleport both
// combatants to their arena spawn, announce the battle, start the countdown,
// and occupy the arena.
func (d *Dispatcher) startDuel(w *world.World, requester, accepter int) {
	d.duel = duelArena{active: true, player1: requester, player2: accepter, ticksLeft: duelTicks}
	if re := w.Entity(requester); re != nil {
		d.duel.name1 = re.Name
		d.duel.who1 = duelistOf(w, requester, re)
	}
	if ae := w.Entity(accepter); ae != nil {
		d.duel.name2 = ae.Name
		d.duel.who2 = duelistOf(w, accepter, ae)
	}

	if rs := w.Session(requester); rs != nil {
		d.doTeleport(w, rs, duelSpawn1X, duelSpawn1Y)
	}
	if as := w.Session(accepter); as != nil {
		d.doTeleport(w, as, duelSpawn2X, duelSpawn2Y)
	}

	// DoRanking's conn is the accepter, so the accepter is named first.
	started := fmt.Sprintf(battleStarted, d.duel.name2, d.duel.name1)
	parm := protocol.EncodeStandardParm(int32(duelStepTicks*duelTicks - 2))
	for _, conn := range [2]int{accepter, requester} {
		if cs := w.Session(conn); cs != nil {
			d.sendClientMessage(w, cs, started)
			w.SendTo(cs, protocol.Header{Type: protocol.MsgStartTime, ID: protocol.IDScene}, parm)
		}
	}
}

// sweepDuelInvites expires pending duel invites once their wall-clock deadline
// passes (mirrors sweepGuilty's shape, pkmode.go:97-105) — the "recusado/
// timeout" cleanup the issue's acceptance criteria calls for.
func (d *Dispatcher) sweepDuelInvites(w *world.World) {
	now := time.Now().Unix()
	w.ForEachPlayer(func(s *world.Session, _ *world.Entity) {
		if s.DuelTarget != 0 && now >= s.DuelTargetExpiry {
			s.DuelTarget = 0
		}
	})
}

// sweepDuelArena resolves the active duel: countdown, liveness/bounds checks,
// and (for the closing-wall visual) the shrinking-box self-damage. Ports
// ProcessRanking (Server.cpp:8786-8989) as a tick-driven poll rather than a
// per-hit special case, matching the legacy design: one step every
// duelStepTicks world ticks, a liveness scan every duelCheckEvery steps.
func (d *Dispatcher) sweepDuelArena(w *world.World) {
	if !d.duel.active {
		return
	}
	d.duel.subTicks++
	if d.duel.subTicks < duelStepTicks {
		return
	}
	d.duel.subTicks = 0

	d.duel.ticksLeft--
	if d.duel.ticksLeft%duelCheckEvery == 0 {
		if n1, n2 := d.duelSurvivors(w); n1 == 0 || n2 == 0 {
			d.duel.ticksLeft = 0
		}
	}
	d.applyDuelWall(w, d.duel.ticksLeft)
	if d.duel.ticksLeft > 0 {
		return // still fighting
	}

	// The side with more survivors wins; for a 1v1 each count is 0 or 1.
	n1, n2 := d.duelSurvivors(w)
	switch {
	case n1 == n2:
		d.concludeDuelDraw(w) // timeout, or both gone at once
	case d.duel.guild1 != 0:
		d.concludeGuildDuelWin(w, n1 > n2)
	case n1 > n2:
		d.concludeDuelWin(w, d.duel.player1, d.duel.player2)
	default:
		d.concludeDuelWin(w, d.duel.player2, d.duel.player1)
	}
}

// duelSurvivors counts the live fighters of each side inside the arena.
func (d *Dispatcher) duelSurvivors(w *world.World) (n1, n2 int) {
	if d.duel.guild1 == 0 {
		if d.duelantAlive(w, d.duel.player1) {
			n1 = 1
		}
		if d.duelantAlive(w, d.duel.player2) {
			n2 = 1
		}
		return n1, n2
	}
	w.ForEachPlaying(-1, func(_ *world.Session, e *world.Entity) {
		if e.HP <= 0 || !duelArenaBox.contains(e.X, e.Y) {
			return
		}
		switch e.Guild {
		case d.duel.guild1:
			n1++
		case d.duel.guild2:
			n2++
		}
	})
	return n1, n2
}

// concludeGuildDuelWin announces the winning guild and clears the arena. The
// legacy only logs the guild result (the "RNK" record), so nothing is saved.
func (d *Dispatcher) concludeGuildDuelWin(w *world.World, firstWon bool) {
	done := d.duel
	d.duel = duelArena{}
	winner, loser := done.name1, done.name2
	if !firstWon {
		winner, loser = loser, winner
	}
	d.log.Info("guild duel result", "winner", winner, "loser", loser, "guild1", done.guild1, "guild2", done.guild2)
	d.duelNoticeArea(w, fmt.Sprintf(duelWinBy, winner, loser))
	d.duelClearArea(w)
}

// duelantAlive reports whether conn is still a live, in-bounds duel
// participant: connected, HP > 0, and inside the arena box. A disconnect
// (removeSession already nils the registry) or stepping out of bounds ends
// their side, mirroring ProcessRanking's per-tick liveness scan.
func (d *Dispatcher) duelantAlive(w *world.World, conn int) bool {
	s := w.Session(conn)
	e := w.Entity(conn)
	if s == nil || s.Mode != world.UserPlay || e == nil || e.HP <= 0 {
		return false
	}
	return e.X >= duelBoxX1 && e.X <= duelBoxX2 && e.Y >= duelBoxY1 && e.Y <= duelBoxY2
}

// duelantName looks up conn's name from the (still-active) arena snapshot —
// not from the live entity, which may already be gone (a disconnected loser).
func (d *Dispatcher) duelantName(conn int) string {
	switch conn {
	case d.duel.player1:
		return d.duel.name1
	case d.duel.player2:
		return d.duel.name2
	default:
		return ""
	}
}

// concludeDuelWin ends the active duel with winner beating loser: announces
// the result, clears the arena, records the result, and frees the arena.
func (d *Dispatcher) concludeDuelWin(w *world.World, winner, loser int) {
	winnerName, loserName := d.duelantName(winner), d.duelantName(loser)
	winnerWho, loserWho := d.duelist(winner, winnerName), d.duelist(loser, loserName)
	d.duel = duelArena{}

	d.duelNoticeArea(w, fmt.Sprintf(duelWinBy, winnerName, loserName))
	d.duelClearArea(w)
	if winnerName != "" && loserName != "" {
		d.recordDuelResult(w, winnerWho, loserWho)
	}
}

// concludeDuelDraw ends the active duel with no winner (timeout, or both
// sides eliminated at once): announces the draw and clears the arena, exactly
// like a win (the legacy ClearAreaTeleport runs either way). Draws aren't
// persisted — RecordDuelResult only tracks wins/losses.
func (d *Dispatcher) concludeDuelDraw(w *world.World) {
	name1, name2 := d.duel.name1, d.duel.name2
	d.duel = duelArena{}

	d.duelNoticeArea(w, fmt.Sprintf(duelDraw, name1, name2))
	d.duelClearArea(w)
}

// duelNoticeArea ports ProcessRanking's two SendNoticeArea calls
// (SendFunc.cpp:247): the result goes to everyone in the spectator box and in
// the arena — the duelists, while still inside, and any watcher.
func (d *Dispatcher) duelNoticeArea(w *world.World, text string) {
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if duelWatchBox.contains(e.X, e.Y) || duelArenaBox.contains(e.X, e.Y) {
			d.sendClientMessage(w, s, text)
		}
	})
}

// duelClearArea ports ClearAreaTeleport(kRanking..., 2572, 1752) (Server.cpp:
// 6388): everyone still inside the arena goes to the exit point, and whoever
// died there comes back with HP 1. A duelist who already left the box is not
// moved, as in the legacy.
func (d *Dispatcher) duelClearArea(w *world.World) {
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if !duelArenaBox.contains(e.X, e.Y) {
			return
		}
		if e.HP <= 0 {
			e.HP = 1
			s.ReqHp = 1
			d.sendScore(w, s, e)
			d.sendSetHpMp(w, s, e)
		}
		d.doTeleport(w, s, duelExitX, duelExitY)
	})
}

// duelWallEffect is the legacy EnvEffect id used for every closing-wall visual
// call in ProcessRanking (Server.cpp: `SendEnvEffect(..., 32, 0)`, repeated for
// every stage/quadrant). EffectParm is always 0.
const duelWallEffect = 32

// duelStage buckets ticksLeft into ProcessRanking's three closing-wall stages
// (Server.cpp:8834-8869): 0 = no wall yet, 1/2/3 = progressively narrower.
// Shared by duelWallDamageStages and duelWallEffectStages so the thresholds
// only exist once.
func duelStage(ticksLeft int) int {
	switch {
	case ticksLeft >= 180:
		return 0 // legacy: no wall before RankingTime reaches 179 (duelTicks=121 never hits this)
	case ticksLeft >= 120:
		return 1
	case ticksLeft >= 60:
		return 2
	default:
		return 3
	}
}

// duelWallDamageStages and duelWallEffectStages are direct 1:1 ports of
// ProcessRanking's three closing-wall stages (Server.cpp:8834-8869), indexed
// by duelStage. The damage boxes are the "wall" strips themselves (anyone
// standing there takes duelWallDamage); the effect boxes are the same
// geometry split into the visual quadrants the client renders. All box
// coordinates are relative to the arena bounds (duelBoxX1/Y1/X2/Y2).
var duelWallDamageStages = [4][]duelBox{
	0: nil,
	1: {{duelBoxX1, duelBoxY1, duelBoxX2, 4019}, {duelBoxX1, 4070, duelBoxX2, duelBoxY2}},
	2: {{duelBoxX1, duelBoxY1, duelBoxX2, 4034}, {duelBoxX1, 4055, duelBoxX2, duelBoxY2}},
	3: {{duelBoxX1, duelBoxY1, duelBoxX2, 4042}, {duelBoxX1, 4046, duelBoxX2, duelBoxY2}},
}

var duelWallEffectStages = [4][]duelBox{
	0: nil,
	1: {
		{duelBoxX1, duelBoxY1, 168, 4018}, {duelBoxX1, 4071, 168, duelBoxY2},
		{169, duelBoxY1, duelBoxX2, 4018}, {169, 4071, duelBoxX2, duelBoxY2},
	},
	2: {
		{duelBoxX1, duelBoxY1, 168, 4018}, {duelBoxX1, 4071, 168, duelBoxY2},
		{duelBoxX1, 4019, 168, 4030}, {duelBoxX1, 4059, 168, 4070},
		{168, duelBoxY1, duelBoxX2, 4018}, {168, 4071, duelBoxX2, duelBoxY2},
		{168, 4019, duelBoxX2, 4030}, {168, 4059, duelBoxX2, 4070},
	},
	3: {
		{duelBoxX1, duelBoxY1, 168, 4018}, {duelBoxX1, 4071, 168, duelBoxY2},
		{duelBoxX1, 4019, 168, 4030}, {duelBoxX1, 4059, 168, 4070},
		{duelBoxX1, 4031, 168, 4042}, {duelBoxX1, 4047, 168, 4058},
		{168, duelBoxY1, duelBoxX2, 4018}, {168, 4071, duelBoxX2, duelBoxY2},
		{168, 4019, duelBoxX2, 4030}, {168, 4059, duelBoxX2, 4070},
		{168, 4031, duelBoxX2, 4042}, {168, 4047, duelBoxX2, 4058},
	},
}

// applyDuelWall ports SendDamage/SendEnvEffect for the current closing-wall
// stage: any live player caught in a wall strip is floored down by 2000 HP
// (or to 1), and the shrinking box outline is broadcast to in-view watchers.
// Like the legacy, it runs once per ProcessRanking step (every duelStepTicks).
func (d *Dispatcher) applyDuelWall(w *world.World, ticksLeft int) {
	stage := duelStage(ticksLeft)
	for _, box := range duelWallDamageStages[stage] {
		w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
			if e.HP <= 0 || !box.contains(e.X, e.Y) {
				return
			}
			duelWallDamage(s, e)
			d.sendSetHpMp(w, s, e)
		})
	}
	for _, box := range duelWallEffectStages[stage] {
		body := protocol.EncodeEnvEffect(box.x1, box.y1, box.x2, box.y2, duelWallEffect, 0)
		cx, cy := box.x1+(box.x2-box.x1)/2, box.y1+(box.y2-box.y1)/2
		w.ForEachInViewAt(cx, cy, 0, func(vs *world.Session, _ *world.Entity) {
			w.SendTo(vs, protocol.Header{Type: protocol.MsgEnvEffect, ID: protocol.IDScene}, body)
		})
	}
}

// duelWallDamage floors e's HP down by 2000, or to 1 if already below (the
// port of SendDamage's punishing effect, Server.cpp:5970-6009), going through
// damageReqHp so the regen tick doesn't immediately heal it back (issue #99).
func duelWallDamage(s *world.Session, e *world.Entity) {
	dmg := int32(2000)
	if e.HP < dmg {
		dmg = e.HP - 1
	}
	if dmg <= 0 {
		return
	}
	e.HP -= dmg
	damageReqHp(s, e, dmg)
}

// recordDuelResult persists the win/loss off the loop (World.GoDetached — not
// bound to either session, since one side may already be gone by the time this
// runs), mirroring the async dbServer-call pattern used elsewhere (e.g.
// createCharacter, character.go:51-75).
func (d *Dispatcher) recordDuelResult(w *world.World, winner, loser world.Duelist) {
	p := w.Persistence()
	w.GoDetached(func() func(*world.World) {
		if err := p.RecordDuelResult(context.Background(), winner, loser); err != nil {
			return func(*world.World) {
				d.log.Warn("duel result: persistence failed", "winner", winner, "loser", loser, "err", err)
			}
		}
		return nil
	})
}

// duelistOf snapshots the DB identity of a duel side at startDuel.
func duelistOf(w *world.World, conn int, e *world.Entity) world.Duelist {
	who := world.Duelist{Name: e.Name}
	if s := w.Session(conn); s != nil {
		who.AccountID, who.Slot = s.AccountID, s.Slot
	}
	return who
}

// duelist returns the snapshotted identity of conn's side, or a name-only one.
func (d *Dispatcher) duelist(conn int, name string) world.Duelist {
	switch conn {
	case d.duel.player1:
		return d.duel.who1
	case d.duel.player2:
		return d.duel.who2
	default:
		return world.Duelist{Name: name}
	}
}
