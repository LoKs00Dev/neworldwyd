package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// SpawnBuffs is what SetAffect and SetTick would put on a fresh mob for each
// skill, with time 30000 and level 200 (Server.cpp:9209-9300).
func SpawnBuffs(spells *content.SkillData) map[int][]world.Affect {
	out := map[int][]world.Affect{}
	if spells == nil {
		return out
	}
	for skill := 1; skill < content.MaxSkillIndex; skill++ {
		sp, ok := spells.Get(skill)
		if !ok {
			continue
		}
		duration := uint32((sp.AffectTime + 1) * 300)
		if sp.AffectType > 0 {
			out[skill] = append(out[skill], world.Affect{Type: uint8(sp.AffectType), Value: uint8(sp.AffectValue), Level: 200, Time: duration})
		}
		if sp.TickType > 0 {
			tick := world.Affect{Type: uint8(sp.TickType), Value: uint8(sp.TickValue), Level: 200, Time: duration}
			if t := sp.TickType; t == 1 || t == 3 || t == 10 {
				tick.Time = 2
			}
			out[skill] = append(out[skill], tick)
		}
	}
	return out
}
