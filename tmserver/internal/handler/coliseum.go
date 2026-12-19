package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Daily Coliseum in Azran (GuildProcess, Server.cpp:6941-7060; ColoState). The
// legacy runs it at GuildHour and NewbieHour, both 20 in the shipped build, so
// only the GuildHour waves (blocks 0-2) and the level cap ever happen.
const (
	coliseumIdle      = 8   // ColoState at boot (Server.cpp:661) and after the event
	coliseumMinLevel  = 150 // Colo150Limit (_MSG_Action.cpp:326) and ClearAreaLevel
	coliseumKickLevel = 400
)

var (
	coliseumArena      = areaBox{2604, 1708, 2648, 1744}
	coliseumInnerDoors = [...]int{15, 16, 17, 18, 19} // SetColoseumDoor2: the five item-471 doors at x=2624
)

// coliseumState is ColoState plus Colo150Limit. Loop-only.
type coliseumState struct {
	state    uint8
	levelCap bool
}

// coliseumWaves are the GenerateColoseum blocks per state entered (4..7).
var coliseumWaves = map[uint8][]int{4: {1}, 5: {0, 1}, 6: {1, 2}, 7: {1, 2}}

// coliseumNewbieWaves are the same states at NewbieHour (Server.cpp:6958-7040).
var coliseumNewbieWaves = map[uint8][]int{4: {6}, 5: {5, 6}, 6: {6, 7}, 7: {6, 7}}

// tickColiseum advances at most one step per ProcessMinTimer pass.
func (d *Dispatcher) tickColiseum(w *world.World) {
	now := d.now()
	c := &d.coliseum
	// Server.cpp:6942: the daily event runs at GuildHour (blocks 0-2) and at
	// NewbieHour (blocks 5-7, with the level cap).
	guildHour, newbieHour := now.Hour() == d.guildWarHour, now.Hour() == d.newbieHour
	if !guildHour && !newbieHour {
		return
	}
	waves, first := coliseumWaves, 0
	if !guildHour {
		waves, first = coliseumNewbieWaves, 5
	}
	minute := now.Minute()
	switch {
	case c.state == coliseumIdle && minute < 3:
		*c = coliseumState{}
	case c.state == 0 && minute >= 3:
		c.state = 1
		d.setDoors(w, coliseumDoors[:], world.StateLocked)
		if newbieHour { // Server.cpp:7053: Colo150Limit only at NewbieHour
			c.levelCap = true
			d.clearAreaLevel(w, coliseumArena, coliseumMinLevel, coliseumKickLevel)
		}
	case c.state == 1 && minute >= 4:
		c.state = 2
		d.generateColiseum(w, first)
	case c.state == 2 && minute >= 5:
		c.state = 3
		d.setDoors(w, coliseumInnerDoors[:], world.StateOpen)
	case c.state == 3 && minute >= 7, c.state == 4 && minute >= 9, c.state == 5 && minute >= 11, c.state == 6 && minute >= 13:
		c.state++
		for _, gen := range waves[c.state] {
			d.generateColiseum(w, gen)
		}
	case c.state == 7 && minute >= 15:
		*c = coliseumState{state: coliseumIdle}
		d.setDoors(w, coliseumDoors[:], world.StateOpen)
		d.setDoors(w, coliseumInnerDoors[:], world.StateLocked)
		d.deleteColiseum(w)
	}
}

// generateColiseum is GenerateColoseum: 4-7 groups from one wave block.
func (d *Dispatcher) generateColiseum(w *world.World, gen int) {
	for n := 4 + w.Rand().Intn(4); n > 0; n-- {
		d.revealSpawned(w, w.GenerateMob(gen))
	}
}

// deleteColiseum is DeleteColoseum: the wave monsters still alive leave.
func (d *Dispatcher) deleteColiseum(w *world.World) {
	var ids []int
	w.ForEachMob(func(id int, e *world.Entity) {
		if e.HP > 0 && world.IsColiseumGenerator(int(e.GenIndex)) {
			ids = append(ids, id)
		}
	})
	for _, id := range ids {
		w.RemoveGeneratorMob(id, 2)
	}
}

// orcWarriorGen is ORC_GUERREIRO (Basedef.h:352): killing it sends the killer home.
const orcWarriorGen = 3

// generatorKill runs the block-numbered death rules of MobKilled.cpp:1787-1848:
// the Orc_Guerreiro recall and the Coliseum waves' extra dust/stone roll.
// The legacy also has a generator-3 drop branch, dead behind the recall one.
func (d *Dispatcher) generatorKill(w *world.World, ks *world.Session, reward, mob *world.Entity) {
	var item int16
	if isKefraGuard(mob) {
		d.kefraGuardDust(w, reward, mob)
		return
	}
	switch mob.GenIndex {
	case orcWarriorGen:
		if ks != nil {
			d.recall(w, ks, reward)
		}
		return
	case 0, 1, 2:
		switch w.Rand().Intn(14) {
		case 0:
			item = itemOriDust
		case 1:
			item = itemLacDust
		}
	case 5, 6, 7:
		switch w.Rand().Intn(14) {
		case 0:
			item = int16(421 + w.Rand().Intn(7))
		case 1:
			item = itemOriDust
		}
	}
	if item == 0 {
		return
	}
	// Only blocks 5-7 check the height of the kill spot; waves 0-2 do not.
	if mob.GenIndex >= 5 && d.heights != nil {
		if h := int8(d.heights.At(int(mob.X), int(mob.Y))); h <= -40 || h >= 36 {
			return
		}
	}
	it := world.Item{Index: item}
	refine.ItemBonus(&it, 0, false, 0, d.bonusItem(item), w.Rand().Rand) // MobKilled.cpp:1821, 1842
	d.putMobDrop(w, reward, it)
}

// clearAreaLevel is ClearAreaLevel (Server.cpp:6311): players in box whose level
// is within [minLv, maxLv] are revived if dead and recalled.
func (d *Dispatcher) clearAreaLevel(w *world.World, box areaBox, minLv, maxLv int) {
	w.ForEachPlaying(-1, func(s *world.Session, e *world.Entity) {
		if !box.contains(e.X, e.Y) || int(e.Level) < minLv || int(e.Level) > maxLv {
			return
		}
		if e.HP <= 0 {
			e.HP = 2
			d.sendScore(w, s, e)
		}
		d.recall(w, s, e)
	})
}

// coliseumLevelGuard recalls a level 150+ player moving into the arena while the
// Coliseum runs (_MSG_Action.cpp:326-337). It reports whether it did.
func (d *Dispatcher) coliseumLevelGuard(w *world.World, s *world.Session, e *world.Entity, x, y int16) bool {
	if !d.coliseum.levelCap || int(e.Level) < coliseumMinLevel || !coliseumArena.contains(x, y) {
		return false
	}
	d.recall(w, s, e)
	return true
}
