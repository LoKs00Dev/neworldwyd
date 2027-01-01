package world

import (
	"encoding/binary"
	"testing"
)

// TestSpawnBuff: a generator's mobs, followers included, are born with the buff
// of the leader's BaseScore.MaxMp skill (Server.cpp:3662-3668, 3789-3795).
func TestSpawnBuff(t *testing.T) {
	buff := Affect{Type: 22, Value: 100, Level: 200, Time: 300}
	w := New(Config{GridDim: 64, SpawnBuffs: map[int][]Affect{37: {buff}}}, slogDiscard(), nil, nil)
	tmpl := func(skill int, merchant byte) []byte {
		b := make([]byte, 816)
		b[17] = merchant
		binary.LittleEndian.PutUint32(b[64:], uint32(skill))
		return b
	}
	w.RegisterGenerators([]*Generator{
		{MaxNumMob: 2, MinGroup: 1, MaxGroup: 1, LeaderTmpl: tmpl(37, 0), FollowerTmpl: tmpl(0, 0), SegX: [5]int16{10}, SegY: [5]int16{10}},
		{MaxNumMob: 1, LeaderTmpl: tmpl(37, 1), SegX: [5]int16{30}, SegY: [5]int16{30}},
	})

	ids := w.GenerateMob(0)
	if len(ids) != 2 {
		t.Fatalf("spawned %d, want leader and follower", len(ids))
	}
	for _, id := range ids {
		if got := w.Entity(id).Affect[0]; got != buff {
			t.Errorf("mob %d affect = %+v, want %+v", id, got, buff)
		}
	}
	// SetAffect and SetTick refuse a Merchant == 1 mob.
	npc := w.GenerateMob(1)
	if got := w.Entity(npc[0]).Affect[0]; got != (Affect{}) {
		t.Errorf("merchant affect = %+v, want none", got)
	}
	// A lone template (+create, Server.cpp:3357-3363) uses its own skill.
	if got := w.Entity(w.SpawnMob(tmpl(37, 0), 50, 50)).Affect[0]; got != buff {
		t.Errorf("created mob affect = %+v, want %+v", got, buff)
	}
}
