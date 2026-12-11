package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// /summonguild only works from a city tile that allows summoning, and a
// sub-guild medal limits it to members in that city
// (_MSG_MessageWhisper.cpp:897-932, SummonGuild2 Server.cpp:6174).
func TestSummonGuild(t *testing.T) {
	d, w, s, e := startTwoPlayers(t)
	runInLoop(t, w, func() {
		for i := range e {
			e[i].Guild, e[i].GuildLevel = 7, guildLeaderLevel
		}
		const dim = content.AttributeMapDim
		blocked := &content.Grid{Dim: dim, Data: make([]byte, dim*dim)}
		blocked.Data[2093/4*dim+2090/4] = attrNoSummon

		for _, tc := range []struct {
			name             string
			leaderX, leaderY int16
			medal            int16
			attrs            *content.Grid
			wantMove         bool
		}{
			{name: "outside a city", leaderX: 100, leaderY: 100},
			{name: "no-summon tile", leaderX: 2090, leaderY: 2093, attrs: blocked},
			{name: "sub medal, member outside that city", leaderX: 2090, leaderY: 2093, medal: 526},
			{name: "guild medal brings everyone", leaderX: 2090, leaderY: 2093, wantMove: true},
		} {
			d.attrs = tc.attrs
			w.SetEntityPos(s[0].Conn, tc.leaderX, tc.leaderY)
			w.SetEntityPos(s[1].Conn, 1000, 1000)
			e[0].Equip[12] = world.Item{Index: tc.medal}
			d.summonGuild(w, s[0])
			moved := e[1].X != 1000 || e[1].Y != 1000
			if moved != tc.wantMove {
				t.Errorf("%s: member moved=%v, want %v", tc.name, moved, tc.wantMove)
			}
		}
	})
}
