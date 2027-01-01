package world

import "encoding/binary"

// templateMaxMp is STRUCT_MOB.BaseScore.MaxMp, which the legacy reads as the
// skill a mob is born with.
const templateMaxMp = 64

// applySpawnBuff is the SetAffect+SetTick pair of CreateMob and GenerateMob
// (Server.cpp:3357-3363, 3662-3668, 3789-3795). Followers take the skill of
// their group's leader template. The legacy Trovao tick never hits from a
// mob (Server.cpp ProcessAffect breaks at idx >= MAX_USER), so it is visual.
func (w *World) applySpawnBuff(e *Entity, sp MobSpawn) {
	tmpl := sp.Template
	if g := w.GeneratorAt(int(sp.GenIndex)); g != nil && len(g.LeaderTmpl) >= 816 &&
		len(tmpl) > 0 && (&tmpl[0] == &g.LeaderTmpl[0] || len(g.FollowerTmpl) > 0 && &tmpl[0] == &g.FollowerTmpl[0]) {
		tmpl = g.LeaderTmpl
	}
	if len(tmpl) < templateMaxMp+4 || e.NPCType() == 1 {
		return
	}
	copy(e.Affect[:], w.cfg.SpawnBuffs[int(int32(binary.LittleEndian.Uint32(tmpl[templateMaxMp:])))])
}
