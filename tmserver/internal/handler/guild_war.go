package handler

import (
	"context"
	"fmt"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Weekly guild war for the city zones (GuildProcess, Server.cpp:7067-7164;
// DecideWinner :6664; Challange :2863; _MSG_Challange(Confirm).cpp; arena doors
// SetArenaDoor :6563).
const (
	defaultGuildWarDay  = time.Sunday // GuildDay 0; /gm +guildday
	defaultGuildWarHour = 20          // GuildHour, server local time; /gm +guildhour
	guildWarMaxSummon   = 26          // NumGuildBattle
	guildChallengeFame  = 100
	guildTaxBar         = 4011
	guildTaxBarValue    = 1_000_000_000
	guildNoatum         = 4 // owned by whoever holds the other four; never contested

	msgGuildChampionNoSelf = "Dono da zona de guilda n\xe3o pode desafiar a si mesmo."
	msgGuildOnlyMaster     = "Somente o mestre de guilda pode desafiar para uma guerra de guildas."
	msgGuildApplied        = "A candidatura da Guilda ser\xe1 recebida \xe0s 00h00."
	msgGuildThisWeek       = "Guerra de Guild desta semana, Campe\xe3o \xe9 %s e Desafiante \xe9 %s."
	msgGuildNoChallenger   = "Sem desafiante. %s manter\xe1 seu t\xedtulo."
	msgGuildOnlyNamed      = "Dispon\xedvel somente para guildas com nomes."
	msgGuildChallenger     = "[%d Fama]  %s \xe9 o desafiante selecionado."
	msgGuildNeedFame       = "Voc\xea deve apostar acima de %d Fama."
	msgGuildMortalOnly     = "Guerra entre Guildas de Erion \xe9 somente para n\xedvel inferior a 150."
	msgGuildGoldLimit      = "N\xe3o \xe9 poss\xedvel armazenar mais que 2 bilh\xf5es de Gold."
	msgGuildResult         = "Guilda %s venceu Guilda %s com pontua\xe7\xe3o de %d:%d."
	msgGuildTaxNow         = "Imposto no momento \xe9 %d."
	msgGuildTaxTaken       = "Voc\xea coletou imposto."
	msgChannelOneOnly      = "Dispon\xedvel somente no canal 1."
	msgGuildOtherTown      = "Voc\xea j\xe1 possui cidadania em outro servidor."
)

// guildWarNotices is _NN_Guild_Battle_Notice1-6, indexed by the mode entered.
var guildWarNotices = [6]string{
	"O desafiante foi escolhido.",
	"Para participar da Guerra de Guildas aguarde na cidade em que apostou.",
	"Guerra de Guildas come\xe7ar\xe1 em 3 minutos.",
	"Guera iniciada. Boa sorte!", // legacy typo
	"A Guerra de Guildas foi finalizada.",
	"Iniciando tomada de aplica\xe7\xf5es do desafiante da guerra entre guildas.",
}

// guildWarSpawns is ChargeWarSpawn and ChallangeWarSpawn (Basedef.cpp:54-61).
var guildWarSpawns = [guildNoatum]struct{ champion, challenger [2]int16 }{
	{[2]int16{205, 220}, [2]int16{228, 220}},
	{[2]int16{205, 157}, [2]int16{228, 157}},
	{[2]int16{146, 220}, [2]int16{173, 220}},
	{[2]int16{146, 157}, [2]int16{173, 157}},
}

// guildWarFields holds the four war areas (ClearGuildPKZone).
var guildWarFields = areaBox{128, 128, 256, 256}

// guildWar is WeekMode: 0 challenger chosen, 1 call, 2 summon, 3 war, 4 over
// (tax collection), 5 applications. forced mirrors ForceWeekMode != -1.
type guildWar struct {
	started bool
	mode    uint8
	forced  bool
	force   uint8
}

// guildWarState computes the boot mode on first use (Server.cpp:7983-7999).
func (d *Dispatcher) guildWarState() *guildWar {
	g := &d.guildWar
	if !g.started {
		now := d.now()
		g.started, g.mode = true, 4
		switch {
		case now.Weekday() == (d.guildWarDay+6)%7:
			g.mode = 5
		case now.Weekday() == d.guildWarDay && now.Hour() < d.guildWarHour:
			g.mode = 0
		}
	}
	return g
}

// tickGuildWar advances at most one mode per minute.
func (d *Dispatcher) tickGuildWar(w *world.World) {
	// Without the persisted zones a verdict would overwrite them with zeros.
	if d.tickCount%weatherTickPeriod != 0 || !d.guildStateLoad {
		return
	}
	g := d.guildWarState()
	now := d.now()
	weekday := now.Weekday()
	due := func(next uint8, afterMinute int) bool {
		if g.forced {
			return g.force == next
		}
		return weekday == d.guildWarDay && now.Hour() >= d.guildWarHour && now.Minute() > afterMinute
	}
	var next uint8
	switch {
	case g.mode == 0 && due(1, -1):
		next = 1
	case g.mode == 1 && due(2, 2):
		next = 2
	case g.mode == 2 && due(3, 5):
		next = 3
	case g.mode == 3 && due(4, 20):
		next = 4
	case g.mode == 4 && (g.forced && g.force == 5 || !g.forced && weekday == (d.guildWarDay+6)%7):
		next = 5
	case g.mode == 5 && (g.forced && g.force == 0 || !g.forced && weekday == d.guildWarDay):
		next = 0
	default:
		return
	}
	g.mode = next
	d.noticeAll(w, guildWarNotices[next])
	d.log.Info("guild war mode", "mode", next)
	switch next {
	case 2:
		d.clearGuildWarFields(w)
		d.setDoors(w, arenaDoors[:], world.StateLocked)
		for zone, spawn := range guildWarSpawns {
			if z := d.guildZones[zone]; z.ChallengeGuild != 0 && z.ChargeGuild != 0 {
				d.summonToGuildWar(w, z.ChargeGuild, zone, spawn.champion)
			}
		}
		for zone, spawn := range guildWarSpawns {
			if z := d.guildZones[zone]; z.ChallengeGuild != 0 {
				d.summonToGuildWar(w, z.ChallengeGuild, zone, spawn.challenger)
			}
		}
	case 4:
		d.decideGuildWar(w)
		// New owners get the crown right at the victory, losers lose it.
		w.ForEachPlaying(-1, func(ps *world.Session, pe *world.Entity) { d.clearCrown(w, ps, pe) })
		d.clearGuildWarFields(w)
		d.setDoors(w, arenaDoors[:], world.StateLocked)
		for i := range d.guildZones {
			// ClearChallanger (Server.cpp:8004-8011).
			d.guildZones[i].ChallengeGuild, d.guildZones[i].ChallengeMoney = 0, 0
		}
		d.saveGuildZones(w)
	case 3:
		d.setDoors(w, arenaDoors[:], world.StateOpen)
	case 0:
		for i := range d.guildZones {
			if z := &d.guildZones[i]; i != guildNoatum && z.ChallengeGuild == 0 && z.Victory < 4 {
				z.Victory++
			}
		}
		d.saveGuildZones(w)
	}
}

// clearGuildWarFields ports ClearGuildPKZone (Server.cpp:6422-6441).
func (d *Dispatcher) clearGuildWarFields(w *world.World) {
	var inside []*world.Session
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if guildWarFields.contains(e.X, e.Y) {
			inside = append(inside, s)
		}
	})
	for _, s := range inside {
		if e := w.Entity(s.Conn); e != nil {
			d.recall(w, s, e)
		}
	}
}

// summonToGuildWar is SummonGuild (Server.cpp:6216): members waiting in the contested
// city are pulled to the war spawn. Erion takes them from anywhere, Mortals only.
func (d *Dispatcher) summonToGuildWar(w *world.World, guild uint16, zone int, spawn [2]int16) {
	const erion = 2
	var members []*world.Session
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if e.Guild != guild || len(members) >= guildWarMaxSummon || zone != erion && world.Village(e.X, e.Y) != zone {
			return
		}
		if zone == erion && e.ClassMaster != classMasterMortal {
			d.sendClientMessage(w, s, msgGuildMortalOnly)
			return
		}
		members = append(members, s)
	})
	for _, s := range members {
		if x, y, ok := d.freeCellAtOrNear(w, spawn[0], spawn[1]); ok {
			d.doTeleport(w, s, x, y)
		}
	}
}

// decideGuildWar sums the survivors' levels in each war area. Legacy quirks kept:
// Nippleheim is never judged, and a non-Mortal counts as 1 point.
// Legacy: DecideWinner (Server.cpp:6664-6757).
func (d *Dispatcher) decideGuildWar(w *world.World) {
	const nippleheim = 3
	for zone := 0; zone < nippleheim; zone++ {
		z := &d.guildZones[zone]
		if z.ChallengeGuild == 0 {
			continue
		}
		var champion, challenger int
		w.ForEachPlaying(-1, func(_ *world.Session, e *world.Entity) {
			if world.Arena(e.X, e.Y) != zone || e.HP <= 0 || e.Guild == 0 {
				return
			}
			points := 1
			if e.ClassMaster == classMasterMortal {
				points = int(e.Level)
			}
			switch e.Guild {
			case z.ChargeGuild:
				champion += points
			case z.ChallengeGuild:
				challenger += points
			}
		})
		old, rival := z.ChargeGuild, z.ChallengeGuild
		var text string
		if champion < challenger {
			text = fmt.Sprintf(msgGuildResult, guildName(w, rival), guildName(w, old), challenger, champion)
			z.ChargeGuild, z.Victory = rival, 0
		} else {
			text = fmt.Sprintf(msgGuildResult, guildName(w, old), guildName(w, rival), champion, challenger)
			if z.Victory < 4 {
				z.Victory++
			}
		}
		w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
			if e.Guild != 0 && (e.Guild == old || e.Guild == rival) {
				d.sendClientMessage(w, s, text)
			}
		})
		d.log.Info("guild war result", "zone", zone, "champion", old, "challenger", rival, "score", fmt.Sprintf("%d:%d", champion, challenger))
	}
	if owner := d.guildZones[0].ChargeGuild; d.guildZones[1].ChargeGuild == owner && d.guildZones[2].ChargeGuild == owner && d.guildZones[3].ChargeGuild == owner {
		d.guildZones[guildNoatum].ChargeGuild = owner
	}
}

func guildName(w *world.World, id uint16) string {
	if info, ok := w.GuildInfo(id); ok && info.Name != "" {
		return info.Name
	}
	return fmt.Sprintf("guilda %d", id)
}

// GuildZoneReport (Server.cpp:1089-1104): the zones go to the dbServer.
func (d *Dispatcher) saveGuildZones(w *world.World) {
	p := w.Persistence()
	if p == nil {
		return
	}
	zones := d.guildZones
	w.GoDetached(func() func(*world.World) {
		for _, z := range zones {
			if err := p.SaveGuildZone(context.Background(), z); err != nil {
				d.log.Warn("persist guild zone failed", "zone", z.Zone, "err", err)
			}
		}
		return nil
	})
}

// zoneNPC resolves the NPC a challenge packet names, which must be in view.
func zoneNPC(w *world.World, e *world.Entity, id int32) *world.Entity {
	if id < world.MaxUser || id >= world.MaxMob {
		return nil
	}
	npc := w.Entity(int(id))
	if npc == nil || chebyshev(e.X, e.Y, npc.X, npc.Y) > world.NoViewRange {
		return nil
	}
	return npc
}

// Champion/challenger talk: _MSG_Challange.cpp:121-135.
// challange handles _MSG_Challange (0x028E): a click on a city's war NPC, whose
// level names the zone. It reports the contest, collects the champion's tax or
// opens the application window, by weekly mode.
func (d *Dispatcher) challange(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	id, ok := protocol.StandardParm(payload)
	e := w.Entity(s.Conn)
	if !ok || e == nil || s.Mode != world.UserPlay {
		return
	}
	if d.cfg.SecondaryChannel {
		d.sendClientMessage(w, s, msgChannelOneOnly)
		return
	}
	npc := zoneNPC(w, e, id)
	if npc == nil || npc.Level < 0 || int(npc.Level) >= len(d.guildZones) {
		return
	}
	z := &d.guildZones[npc.Level]
	switch d.guildWarState().mode {
	case 5:
		w.SendTo(s, protocol.Header{Type: protocol.MsgReqChallange}, nil)
	case 4:
		if e.Guild != 0 && e.Guild == z.ChargeGuild && e.GuildLevel == guildLeaderLevel && z.TaxVault > 0 {
			d.collectGuildTax(w, s, e, z)
			return
		}
		sendMobChat(w, int(id), fmt.Sprintf(msgGuildTaxNow, z.TaxVault))
	default:
		champion := guildName(w, z.ChargeGuild)
		if z.ChallengeGuild == 0 {
			sendMobChat(w, int(id), fmt.Sprintf(msgGuildNoChallenger, champion))
			return
		}
		rival := guildName(w, z.ChallengeGuild)
		sendMobChat(w, int(id), fmt.Sprintf(msgGuildChallenger, z.ChallengeMoney, rival))
		sendMobChat(w, int(id), fmt.Sprintf(msgGuildThisWeek, champion, rival))
	}
}

// collectGuildTax pays one item 4011 per billion, or plain gold below a billion.
func (d *Dispatcher) collectGuildTax(w *world.World, s *world.Session, e *world.Entity, z *world.GuildZone) {
	if bars := (z.TaxVault + 1) / guildTaxBarValue; bars == 0 {
		if z.TaxVault+int64(e.Coin) > 2_000_000_000 {
			d.sendClientMessage(w, s, msgGuildGoldLimit)
			return
		}
		e.Coin += int32(z.TaxVault)
		z.TaxVault = 0
		d.sendEtc(w, s, e)
	} else {
		given := 0
		for ; bars > 0; bars-- {
			slot := -1
			for i := range activeCarryLimit(e) {
				if e.Carry[i].Empty() {
					slot = i
					break
				}
			}
			if slot < 0 {
				break
			}
			e.Carry[slot] = world.Item{Index: guildTaxBar}
			d.sendSlot(w, s, world.ItemPlaceCarry, slot, e.Carry[slot])
			// The legacy (vault+1)/1e9 can pay a bar one gold short: clamp at 0.
			z.TaxVault = max(z.TaxVault-guildTaxBarValue, 0)
			given++
		}
		if given == 0 {
			return
		}
	}
	d.sendClientMessage(w, s, msgGuildTaxTaken)
	w.SaveCharacterAsync(s)
	d.persistGuildZone(w, s, *z)
	d.taxDirty = true // re-save in case an older periodic write lands after this one
}

// challangeConfirm handles _MSG_ChallangeConfirm (0x028F): a guild leader spends
// 100 fame to apply; the guild that applied with the most fame becomes the
// challenger. The NPC's MOB.Merchant is 6+zone.
// Legacy: Challange (Server.cpp:2863-2954).
func (d *Dispatcher) challangeConfirm(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	if d.cfg.SecondaryChannel {
		d.sendClientMessage(w, s, msgChannelOneOnly)
		return
	}
	id, _, ok := protocol.StandardParm2(payload)
	e := w.Entity(s.Conn)
	// The legacy trusts the client to confirm only in mode 5; the server checks it.
	if !ok || e == nil || s.Mode != world.UserPlay || d.guildWarState().mode != 5 {
		return
	}
	npc := zoneNPC(w, e, id)
	if npc == nil || npc.NPCType() < 6 || int(npc.NPCType()) >= 6+guildNoatum {
		return
	}
	if npc.Level < 0 || npc.Level >= guildNoatum {
		return
	}
	z := &d.guildZones[npc.Level]
	info, _ := w.GuildInfo(e.Guild)
	var refusal string
	switch {
	case e.Guild == 0 || e.GuildLevel != guildLeaderLevel:
		refusal = msgGuildOnlyMaster
	case z.ChargeGuild == e.Guild:
		refusal = msgGuildChampionNoSelf
	case int(e.Citizen) != d.serverIndex+1:
		refusal = msgGuildOtherTown
	case info.Name == "":
		refusal = msgGuildOnlyNamed
	case info.Fame < guildChallengeFame:
		refusal = fmt.Sprintf(msgGuildNeedFame, guildChallengeFame)
	}
	if refusal != "" {
		sendMobChat(w, int(id), refusal)
		return
	}
	bid := int64(info.Fame)
	d.setGuildFame(w, e.Guild, info.Fame-guildChallengeFame)
	d.sendClientMessage(w, s, msgGuildApplied)
	if z.ChallengeMoney < bid {
		z.ChallengeGuild, z.ChallengeMoney = e.Guild, bid
		d.persistGuildZone(w, s, *z)
	}
}
