package handler

import (
	"strconv"
	"strings"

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
			w.SetGuildFame(uint16(id), gi.Fame+int32(num(2)))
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

// legacyGMSet is "+set <field> <value>" on the caller (imple.cpp:95-470).
func (d *Dispatcher) legacyGMSet(w *world.World, s *world.Session, e *world.Entity, field string, num func(int) int, f []string) bool {
	v := num(2)
	score := func() {
		d.refreshScore(e)
		d.sendScore(w, s, e)
		d.sendSetHpMp(w, s, e)
	}
	switch field {
	case "double": // +set double <n>: DOUBLEMODE = n, nonzero doubles PvE EXP (imple.cpp:1024)
		// shortcut: lives until restart or the next world_event_config change; the
		// web panel (double_exp_enabled) is the persistent switch.
		d.expEvents.DoubleMode = v != 0
		d.log.Info("gm double exp", "conn", s.Conn, "on", v != 0)
		d.sendClientMessage(w, s, "SET DOUBLEMODE")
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
		w.Send(s, protocol.MsgCNFGetItem, slotPayload(slot))
		d.log.Info("gm item", "account", s.AccountName, "item", it.Index, "effects", it.Effects, "slot", slot)
	default:
		return false
	}
	d.sendClientMessage(w, s, "set "+field)
	return true
}
