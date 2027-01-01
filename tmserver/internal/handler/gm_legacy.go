package handler

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/level"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// legacyGMMaxLevel is the "+set level" cap (imple.cpp:126).
const legacyGMMaxLevel = 2010

// runLegacyGM ports the original "/gm +cmd a b c" syntax (imple.cpp ProcessImple,
// Source/Comandos GM.txt). Authority is still the account role checked by
// runGMCommand, never the legacy "Level >= 1000" tiers. Reports false for a
// command this port does not know.
func (d *Dispatcher) runLegacyGM(w *world.World, s *world.Session, line string) bool {
	e := w.Entity(s.Conn)
	if e == nil {
		return true
	}
	f := strings.Fields(line)
	if len(f) == 0 {
		return false
	}
	// num mirrors the legacy sscanf("%d") of a missing/bad token: 0.
	num := func(i int) int {
		if i >= len(f) {
			return 0
		}
		n, _ := strconv.Atoi(f[i]) // a bad token reads as 0, like sscanf
		return n
	}
	rest := func(i int) string {
		if i >= len(f) {
			return ""
		}
		return strings.Join(f[i:], " ")
	}
	switch strings.ToLower(f[0]) {
	case "set":
		if len(f) < 2 {
			return false
		}
		return d.legacyGMSet(w, s, e, strings.ToLower(f[1]), num, f)
	case "notice":
		d.gmNotice(w, s, rest(1))
	case "kick":
		d.gmKick(w, s, rest(1))
	case "weekmode": // +weekmode 0..5 forces the guild war; anything else unforces (imple.cpp:827)
		g := d.guildWarState()
		if n := num(1); len(f) > 1 && n >= 0 && n <= 5 {
			g.forced, g.force, g.mode = true, uint8(n), uint8((n+5)%6)
			d.sendClientMessage(w, s, "FORCE GUILD MODE")
		} else {
			g.forced = false
			d.sendClientMessage(w, s, "WEEKLY GUILD MODE")
		}
	case "weather":
		d.gmWeather(w, s, rest(1))
	case "guildfame":
		if len(f) > 1 && strings.EqualFold(f[1], "set") {
			d.gmSetGuildFame(w, s, rest(2))
		}
	case "fame": // +fame <guild> <add>
		if id := num(1); id > 0 && id < 65536 {
			gi, _ := w.GuildInfo(uint16(id))
			d.setGuildFame(w, uint16(id), gi.Fame+int32(num(2)))
			d.sendClientMessage(w, s, "FAME")
		}
	case "teleport": // +teleport x y; values < 100 are 128-cell map blocks (imple.cpp:1795)
		x, y := num(1), num(2)
		if x < 100 {
			x = x*128 + 64
		}
		if y < 100 {
			y = y*128 + 64
		}
		if x >= 0 && x < 4096 && y >= 0 && y < 4096 {
			d.doTeleport(w, s, int16(x), int16(y))
		}
	case "learn":
		e.LearnedSkill = -1
		d.sendEtc(w, s, e)
		d.sendClientMessage(w, s, "LEARN")
	case "class":
		e.Class = uint8(num(1))
		d.sendEtc(w, s, e)
		d.sendClientMessage(w, s, "CLASS")
	case "buff": // +buff <affect type>: Affect[0] for 162000 ticks
		e.Affect[0] = world.Affect{Type: uint8(num(1)), Time: 162000}
		d.refreshScore(e)
		d.sendScore(w, s, e)
		d.sendAffect(w, s, e)
		d.sendClientMessage(w, s, "BUFF")
	case "nobuff":
		d.clearBuffs(w, s)
		d.sendClientMessage(w, s, "NOBUFF")
	case "emotion":
		d.sendRefineMotion(w, s, s.Conn, num(1), num(2))
		d.sendClientMessage(w, s, "EMOTION")
	case "cp":
		e.PKPoint = uint8(max(1, min(num(1), int(pkPointMax))))
		d.broadcastPKState(w, s, e)
		d.sendClientMessage(w, s, "CP")
	case "frag":
		e.TotKill = uint16(num(1))
		d.broadcastPKState(w, s, e)
		d.sendClientMessage(w, s, "FRAG")
	case "kill": // +kill <mob name>, '_' stands for a space
		name := strings.ReplaceAll(rest(1), "_", " ")
		var victims []*world.Entity
		w.ForEachMob(func(_ int, m *world.Entity) {
			if m.Name == name && m.HP > 0 {
				victims = append(victims, m)
			}
		})
		for _, m := range victims {
			m.HP = 0
			d.mobKilled(w, e, m)
		}
		d.sendClientMessage(w, s, "KILL")
	case "killkefra": // imple.cpp:1660: MobKilled on every KEFRA_BOSS mob, credited to the GM
		var bosses []*world.Entity
		w.ForEachMob(func(_ int, m *world.Entity) {
			if isKefraBoss(m) && m.HP > 0 {
				bosses = append(bosses, m)
			}
		})
		for _, m := range bosses {
			m.HP = 0
			d.mobKilled(w, e, m)
		}
		d.sendClientMessage(w, s, "KILLKEFRA")
	case "createkefra": // imple.cpp +createkefra: the boss cycle is alive again
		if st, loaded := w.KefraState(); loaded {
			st.Defeated = false
			st.Revision++
			w.SetKefraState(st)
			d.expEvents.KefraLive = false // legacy name: true means defeated
			d.spawnKefraMobs(w)
			d.saveKefra(w, d.now())
			d.sendClientMessage(w, s, "CREATE KEFRA")
		}
	case "soul": // +soul <n>: pMob.extra.Soul of the GM
		if n := num(1); len(f) > 1 && n >= 0 && n <= 255 {
			e.Soul = uint8(n)
			d.refreshScore(e)
			d.sendScore(w, s, e)
			d.sendClientMessage(w, s, "SOUL")
		}
	case "dropitem": // +dropitem 0|1: isDropItem
		if len(f) > 1 {
			d.cfg.DropItem = num(1) != 0
			d.sendClientMessage(w, s, "DROP ITEM")
		}
	case "maxnightmare": // +maxnightmare <n>: counted admissions per map/cycle
		if n := num(1); n > 0 {
			d.cfg.MaxNightmare = n
			d.sendClientMessage(w, s, "MAXNIGHTMARE")
		}
	case "partydif":
		if n := num(1); n > 0 {
			d.partyDif = n
			d.sendClientMessage(w, s, "PARTY DIF")
		}
	case "battleroyal": // +battleroyal <item>: reward; 0 turns the event off (imple.cpp:930)
		if n := num(1); len(f) > 1 && n >= 0 && n < 6500 { // MAX_ITEMLIST
			d.royale.item = n
			d.sendClientMessage(w, s, "CHANGE BATTLE ROYAL REWARD")
		}
	case "statsapphire": // +statsapphire (0-64): Mestre Haby's price
		if n := num(1); len(f) > 1 && n >= 0 && n <= 64 {
			d.statSapphire = n
			d.sendClientMessage(w, s, "CHANGE STAT SAPPHIRE")
		}
	case "guildday": // +guildday <0..6>, 0 = Sunday
		if n := num(1); len(f) > 1 && n >= 0 && n <= 6 {
			d.guildWarDay = time.Weekday(n)
			d.sendClientMessage(w, s, "SET GUILD BATTLE DAY")
		}
	case "guildhour": // +guildhour <0..23>: also moves the Coliseum
		if n := num(1); len(f) > 1 && n >= 0 && n <= 23 {
			d.guildWarHour = n
			d.sendClientMessage(w, s, "SET GUILD BATTLE HOUR")
		}
	case "newbiehour": // +newbiehour <0..23>: hour of the newbie Coliseum (imple.cpp:819)
		if n := num(1); len(f) > 1 && n >= 0 && n <= 23 {
			d.newbieHour = n
			d.sendClientMessage(w, s, "SET NEWBIE BATTLE HOUR")
		}
	case "snoop": // +snoop: toggles MSV_SNOOP (bit 0 of Merchant) and refreshes the score (imple.cpp:1567)
		if e.Merchant&msvSnoop != 0 {
			e.Merchant &^= msvSnoop
			d.sendClientMessage(w, s, "SNOOP OFF")
		} else {
			e.Merchant |= msvSnoop
			d.sendClientMessage(w, s, "SNOOP ON")
		}
		d.refreshScore(e)
		d.sendScore(w, s, e)
	case "impost": // +impost: empties every city tax vault (imple.cpp:1169, GuildImpostoID[i] Exp = 0)
		for i := range d.guildZones {
			d.guildZones[i].TaxVault = 0
		}
		d.taxDirty = true
		d.sendClientMessage(w, s, "IMPOST")
	case "generate": // +generate <NPCGener index>: spawn the block at the GM
		n := num(1)
		if w.GeneratorAt(n) == nil || n <= 0 {
			d.sendClientMessage(w, s, "generation index wrong")
			return true
		}
		d.revealSpawned(w, w.GenerateMobAt(n, e.X, e.Y))
	case "create": // +create <boss file>
		d.gmCreate(w, s, e, rest(1))
	case "reloadnpc":
		d.gmReloadNPC(w, s)
	case "reloadguild":
		d.gmReloadGuild(w, s, "RELOADGUILD")
	case "readguildname":
		d.gmReloadGuild(w, s, "READ GUILD NAME")
	case "attmap":
		d.gmAttributeMap(w, s, e)
	case "trn":
		d.gmRefreshView(w, s, e)
	case "event":
		d.gmEventStatus(w, s)
	case "saveall":
		d.gmSaveAll(w, s)
	case "trsource", "trtarget", "trrate":
		d.gmTreasure(w, s, strings.ToLower(f[0]), num)
	case "gift": // +gift <name> <item> [ef1 v1 ef2 v2 ef3 v3], '_' stands for a space
		d.gmGift(w, s, f, num)
	case "gtorrehour": // +gtorrehour <0..23>: hour of the weekday tower war
		if n := num(1); len(f) > 1 && n >= 0 && n <= 23 {
			d.events.tower.Hour = n
			d.sendClientMessage(w, s, "GTorre HOUR")
		}
	case "mute": // +mute <name> toggles CUser.MuteChat (imple.cpp:1517)
		var t *world.Session
		if len(f) > 1 {
			t, _ = w.SessionByName(f[1])
		}
		if t == nil {
			d.notify(w, s, NoticeNotConnected)
			return true
		}
		t.MuteChat = !t.MuteChat
		d.sendClientMessage(w, s, "MUTE")
		d.sendClientMessage(w, t, chatProhibition)
	case "muteall", "desmuteall": // imple.cpp:1537-1565; the legacy loop also stops at the first empty slot (bug), here every player is covered
		mute := strings.ToLower(f[0]) == "muteall"
		w.ForEachPlayer(func(ts *world.Session, _ *world.Entity) {
			ts.MuteChat = mute
			if mute {
				d.sendClientMessage(w, ts, chatProhibition)
			}
		})
		if mute {
			d.sendClientMessage(w, s, "MUTE ALL")
		} else {
			d.sendClientMessage(w, s, "DESMUTE ALL")
		}
	case "chiefnotice": // +chiefnotice <text>: panel to every guild leader (SendNoticeChief)
		text := rest(1)
		w.ForEachPlayer(func(ts *world.Session, te *world.Entity) {
			if te.GuildLevel == 9 && te.Guild > 0 {
				d.sendClientMessage(w, ts, text)
			}
		})
		d.sendClientMessage(w, s, "CHIEFNOTICE")
	case "chiefsummon": // SendSummonChief (SendFunc.cpp:195): leaders of a city-holding guild go to its zone
		w.ForEachPlayer(func(ts *world.Session, te *world.Entity) {
			if te.GuildLevel != 9 || te.Guild == 0 {
				return
			}
			zone := -1
			for k, z := range d.guildZones {
				if z.ChargeGuild != 0 && int(z.ChargeGuild)+d.serverIndex<<12 == int(te.Guild) {
					zone = k
					break
				}
			}
			if zone < 0 {
				return // the legacy returns for the whole loop here; skipping this leader is the safe reading
			}
			tx := 7*d.serverIndex/5 + 317
			ty := 4025 - 2*d.serverIndex%5
			if d.serverIndex/5 != 0 {
				tx += zone
			} else {
				tx -= zone
			}
			d.doTeleport(w, ts, int16(tx), int16(ty))
		})
		d.sendClientMessage(w, s, "CHIEFSUMMON")
	case "rebuild": // RebuildGenerator (Server.cpp:3814)
		for _, c := range w.RebuildGenerators() {
			d.log.Info("rebuild generator", "idx", c[0], "old", c[1], "new", c[2])
		}
		d.sendClientMessage(w, s, "REBUILDGENERATOR")
	case "waterexp", "nigexp": // +waterexp <room 0=N 1=M 2=A> <exp> (imple.cpp:1206, 1390)
		room, xp := num(1), int64(num(2))
		start, end, done := 183, 191, "WATER EXP CHANGED" // Water A
		if strings.ToLower(f[0]) == "nigexp" {
			start, end, done = 2385, 2394, "NIGHTMARE EXP CHANGED"
			switch room {
			case 0:
				start, end = 2368, 2375
			case 1:
				start, end = 2377, 2384
			}
		} else {
			switch room {
			case 0:
				start, end = 171, 179
			case 1: // the legacy loop ends at WATER_N_INITIAL+8 (typo); the M room is 10..18
				start, end = 10, 18
			}
		}
		for i := start; i <= end; i++ {
			// Exp = xp * Leader level / FREEEXP; in memory only, the legacy also rewrote ./npc/<name>
			w.SetGeneratorLeaderExp(i, xp*int64(w.GeneratorLeaderLevel(i))/freeExpLevel)
		}
		d.sendClientMessage(w, s, done)
	case "gsummon": // +gsummon <guild>
		g := uint16(num(1))
		d.legacySummon(w, s, e, func(te *world.Entity) bool { return g != 0 && te.Guild == g })
	case "allsummon":
		d.legacySummon(w, s, e, func(*world.Entity) bool { return true })
		d.sendClientMessage(w, s, "ALLSUMMON")
	default:
		return false
	}
	return true
}

// SummonServer (Server.cpp:9853-9864) moving each one as DoGreatTeleport (Server.cpp:9189-9207).
// legacySummon pulls every other in-play player matching keep to the caller
// (SummonGuild / SummonServer).
func (d *Dispatcher) legacySummon(w *world.World, s *world.Session, e *world.Entity, keep func(*world.Entity) bool) {
	var targets []*world.Session
	w.ForEachPlaying(s.Conn, func(ts *world.Session, te *world.Entity) {
		if keep(te) {
			targets = append(targets, ts)
		}
	})
	for _, ts := range targets {
		x, y := e.X, e.Y
		if ex, ey, ok := w.EmptyCellNear(x, y); ok {
			x, y = ex, ey
		}
		d.doTeleport(w, ts, x, y)
	}
}

// maxExpRatePct caps "+set rate" (100x).
const maxExpRatePct = 10000

// maxDropRatePct caps "+set droprate" (100x).
const maxDropRatePct = 10000

// setExpRate changes the server-wide monster EXP rate, refusing values outside
// 1..maxExpRatePct.
// shortcut: lives until restart (then NWYD_EXP_RATE); persist it in
// world_event_config if the web panel needs to own it.
func (d *Dispatcher) setExpRate(pct int) bool {
	if pct < 1 || pct > maxExpRatePct {
		return false
	}
	d.expRatePct = pct
	return true
}

// legacyGMSet is "+set <field> <value>" on the caller (imple.cpp:95-470).
func (d *Dispatcher) legacyGMSet(w *world.World, s *world.Session, e *world.Entity, field string, num func(int) int, f []string) bool {
	v := num(2)
	score := func() {
		d.refreshScore(e)
		d.sendScore(w, s, e)
		d.sendSetHpMp(w, s, e)
	}
	switch field {
	case "rate": // +set rate <percent>: server-wide EXP (not in the legacy)
		if !d.setExpRate(v) {
			now := d.expRatePct
			if now == 0 {
				now = 100
			}
			d.sendClientMessage(w, s, fmt.Sprintf("Taxa de EXP atual: %d%%. Use +set rate 1 a %d.", now, maxExpRatePct))
			return true
		}
		d.log.Info("gm exp rate", "conn", s.Conn, "percent", v)
		d.sendClientMessage(w, s, fmt.Sprintf("Taxa de EXP do servidor: %d%%", v))
		return true
	case "droprate": // +set droprate <percent>: server-wide mob item drop chance (not in the legacy)
		// shortcut: lives until restart (then NWYD_DROP_RATE).
		if v < 1 || v > maxDropRatePct {
			now := d.dropRatePct
			if now == 0 {
				now = 100
			}
			d.sendClientMessage(w, s, fmt.Sprintf("Taxa de drop atual: %d%%. Use +set droprate 1 a %d.", now, maxDropRatePct))
			return true
		}
		d.dropRatePct = v
		d.log.Info("gm drop rate", "conn", s.Conn, "percent", v)
		d.sendClientMessage(w, s, fmt.Sprintf("Taxa de drop do servidor: %d%%", v))
		return true
	case "gate", "destroygate", "cgate", "ngate", "ogate", "closearmia", "openarmia", "mgate":
		return d.gmGateCommand(w, s, field, num)
	case "natal": // +set natal <0|1>: neve fixa (gm_natal.go; não existe no legado)
		d.gmNatal(w, s, v != 0)
		return true
	case "dungeonevent": // +set dungeonevent <0|1> (imple.cpp:1041)
		d.noDungeonEvent = v == 0
		if v != 0 {
			d.sendClientMessage(w, s, "SET DUNGEON EVENT ON")
		} else {
			d.sendClientMessage(w, s, "SET DUNGEON EVENT OFF")
		}
		return true
	case "evzone", "evpct":
		d.gmEventScope(w, s, field, f)
		return true
	case "evstart", "evend", "evitem", "evrate", "evindex", "evnotice", "evon", "evdelete":
		d.gmSetEvent(w, s, field, v)
		return true
	case "reloadfile": // +set reloadfile: re-read the rate files (imple.cpp:251)
		d.reloadRates(w, s)
		return true
	case "double": // +set double <n>: DOUBLEMODE = n, nonzero doubles PvE EXP (imple.cpp:1024)
		// shortcut: lives until restart or the next world_event_config change; the
		// web panel (double_exp_enabled) is the persistent switch.
		d.expEvents.DoubleMode = v != 0
		d.log.Info("gm double exp", "conn", s.Conn, "on", v != 0)
		d.sendClientMessage(w, s, "SET DOUBLEMODE")
		return true
	case "potiondelay": // +set potiondelay <ms> (imple.cpp:628)
		if len(f) > 2 && v >= 0 {
			d.potionDelay = int64(v)
			d.log.Info("gm potion delay", "account", s.AccountName, "ms", v)
			d.sendClientMessage(w, s, "SET POTIONDELAY")
		}
		return true
	case "champ", "chall": // +set champ|chall <zone> <guild> (imple.cpp:1052-1081)
		if v < 0 || v >= len(d.guildZones) {
			return true
		}
		guild := uint16(num(3))
		label := "Champion"
		if field == "champ" {
			d.guildZones[v].ChargeGuild = guild
		} else {
			label, d.guildZones[v].ChallengeGuild = "Challanger", guild
		}
		d.saveGuildZones(w)
		d.log.Info("gm guild zone", "account", s.AccountName, "field", field, "zone", v, "guild", guild)
		d.sendClientMessage(w, s, fmt.Sprintf("Set %s Guild - Zone:%d Guild %d", label, v, guild))
		return true
	case "level":
		v = min(max(v, 1), legacyGMMaxLevel)
		if int32(v) > e.Level && int32(v) <= level.MaxLevel {
			d.gmSetLevel(w, s, strconv.Itoa(v)) // normal level-up path (HP/points)
		} else {
			e.Level = int32(v) // legacy writes BaseScore.Level directly
			score()
		}
	case "exp":
		var n int64
		if len(f) > 2 {
			n, _ = strconv.ParseInt(f[2], 10, 64) // bad token reads as 0, like sscanf
		}
		e.Exp = max(n, 0)
		d.sendEtc(w, s, e)
		d.applyLevelUpsWithoutCirclet(w, s, e)
	case "hp":
		e.BaseMaxHP, e.HP = int32(v), int32(v)
		score()
	case "mp":
		e.BaseMaxMP, e.MP = int32(v), int32(v)
		score()
	case "ac":
		e.BaseAC = int32(v)
		score()
	case "dam":
		e.BaseDamage = int32(v)
		score()
	case "str":
		e.BaseStr = int16(v)
		score()
	case "int":
		e.BaseInt = int16(v)
		score()
	case "dex":
		e.BaseDex = int16(v)
		score()
	case "con":
		e.BaseCon = int16(v)
		score()
	case "special0", "special1", "special2", "special3":
		e.BaseSpecial[field[7]-'0'] = int16(v)
		score()
	case "critical":
		e.Critical = uint8(v)
		score()
	case "coin":
		e.Coin = int32(max(v, 0))
		d.sendEtc(w, s, e)
	case "skillbonus":
		e.SkillBonus = uint16(v)
		d.sendEtc(w, s, e)
	case "scorebonus":
		e.ScoreBonus = uint16(v)
		d.sendEtc(w, s, e)
	case "special":
		e.SpecialBonus = uint16(v)
		d.sendEtc(w, s, e)
	case "classmaster":
		e.ClassMaster = uint8(v)
	case "clearskill":
		e.LearnedSkill = 0
		d.sendEtc(w, s, e)
		d.dropForgottenSkills(w, s, e)
	case "sanc": // +set sanc <n>: EF_SANC on Equip[0..7]; +10=250 … +15=255
		for i := 0; i <= 7; i++ {
			if !e.Equip[i].Empty() {
				e.Equip[i].Effects[0] = world.Effect{Effect: efSanc, Value: uint8(v)}
				w.Send(s, protocol.MsgSendItem, protocol.EncodeSendItemBody(protocol.ItemPlaceEquip, i, itemToSel(e.Equip[i])))
			}
		}
		d.refreshEquip(w, s, e)
	case "clearcarry":
		for i := 0; i < world.MaxCarry-4; i++ {
			e.Carry[i] = world.Item{}
			sendCarrySlot(w, s, e, i)
		}
	case "item": // +set item <index> [ef1 v1 ef2 v2 ef3 v3]
		if v <= 0 || v >= world.MaxItem {
			return true
		}
		slot := firstEmptyAccessibleCarry(e)
		if slot < 0 {
			d.notify(w, s, NoticeNoEmptySlot)
			return true
		}
		it := world.Item{Index: int16(v)}
		for k := range it.Effects {
			it.Effects[k] = world.Effect{Effect: uint8(num(3 + 2*k)), Value: uint8(num(4 + 2*k))}
		}
		e.Carry[slot] = it
		d.sendSlot(w, s, world.ItemPlaceCarry, slot, it) // PutItem's SendItem (Server.cpp:1079)
		d.log.Info("gm item", "account", s.AccountName, "item", it.Index, "effects", it.Effects, "slot", slot)
	default:
		return false
	}
	d.sendClientMessage(w, s, "set "+field)
	return true
}

// gmGift is +gift: the item goes to the named player's bag, or, for an NPC, to
// the first free slot of its three shop tabs (imple.cpp "gift").
func (d *Dispatcher) gmGift(w *world.World, s *world.Session, f []string, num func(int) int) {
	id := num(2)
	if len(f) < 3 || id <= 0 || id >= world.MaxItem {
		return
	}
	name := strings.ReplaceAll(f[1], "_", " ")
	it := world.Item{Index: int16(id)}
	for i := range it.Effects {
		it.Effects[i] = world.Effect{Effect: uint8(num(3 + 2*i)), Value: uint8(num(4 + 2*i))}
	}
	if ts, te := w.SessionByName(name); ts != nil && te != nil {
		slot := firstEmptyAccessibleCarry(te)
		if slot < 0 {
			d.notify(w, s, NoticeNoEmptySlot)
			return
		}
		te.Carry[slot] = it
		sendCarrySlot(w, ts, te, slot)
	} else {
		var npc *world.Entity
		w.ForEachMob(func(_ int, m *world.Entity) {
			if npc == nil && m.Name == name {
				npc = m
			}
		})
		if npc == nil {
			d.sendClientMessage(w, s, "MOB not found")
			return
		}
		slot := -1
		for pos := range 27 {
			if i := pos%9 + pos/9*27; npc.Carry[i].Empty() {
				slot = i
				break
			}
		}
		if slot < 0 {
			d.notify(w, s, NoticeNoEmptySlot)
			return
		}
		npc.Carry[slot] = it
	}
	d.log.Info("gm gift", "account", s.AccountName, "to", name, "item", id)
	d.sendClientMessage(w, s, "SET NPCGIFT")
}

// msvSnoop is MSV_SNOOP (Basedef.h:254), bit 0 of Merchant.
const msvSnoop = 0x01
