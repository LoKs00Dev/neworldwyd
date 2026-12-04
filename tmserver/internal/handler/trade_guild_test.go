package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestGuildTradeAllowed(t *testing.T) {
	stamp := func(idx int16, guild uint16) world.Item {
		it := world.Item{Index: idx}
		it.Effects[0] = world.Effect{Effect: efHWordGuild, Value: uint8(guild >> 8)}
		it.Effects[1] = world.Effect{Effect: efLWordGuild, Value: uint8(guild)}
		return it
	}
	offer := func(it world.Item) *world.TradeState {
		return &world.TradeState{Items: [protocol.MaxTrade]world.Item{it}}
	}
	leader := &world.Entity{Guild: 7, GuildLevel: 9}
	member := &world.Entity{Guild: 7}
	member2 := &world.Entity{Guild: 7}
	other := &world.Entity{Guild: 8, GuildLevel: 9}
	cases := []struct {
		name    string
		it      world.Item
		me, opp *world.Entity
		want    bool
	}{
		{"leader hands member medal to member", stamp(508, 7), leader, member, true},
		{"member hands it to leader", stamp(508, 7), member, leader, true},
		{"two plain members", stamp(508, 7), member, member2, false},
		{"other guild's leader", stamp(526, 7), other, member, false},
		{"scroll 446 to own member", stamp(446, 7), leader, member, true},
		{"unstamped medal", world.Item{Index: 529}, leader, member, false},
		{"master medal 509 free", world.Item{Index: 509}, member, member2, true},
		{"747 never", world.Item{Index: 747}, leader, member, false},
		{"ordinary item", world.Item{Index: 400}, member, member2, true},
	}
	for _, c := range cases {
		if got := guildTradeAllowed(offer(c.it), c.me, c.opp); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
