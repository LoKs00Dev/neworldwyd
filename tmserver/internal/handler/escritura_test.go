package handler

import (
	"encoding/binary"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestUseValeScrolls(t *testing.T) {
	for _, tc := range []struct {
		item int16
		x, y int16
	}{
		{itemValeCongelado, 3895, 2878},
		{itemValeDeserto, 1090, 1766},
	} {
		addr, d, w := startCartaServer(t, false)
		c := enterWorldAs(t, addr, "tester")
		drainWaterClient(c)
		runInLoop(t, w, func() {
			e := w.Entity(1)
			e.Carry[0] = stackedItem(tc.item, 2)
			d.useEscritura(w, w.Session(1), e, 0)
			if e.X < tc.x || e.X > tc.x+2 || e.Y < tc.y || e.Y > tc.y+2 {
				t.Errorf("%d: landed at %d,%d", tc.item, e.X, e.Y)
			}
			if itemAmount(e.Carry[0]) != 1 {
				t.Errorf("%d: stack %+v", tc.item, e.Carry[0])
			}
		})
		c.Close()
	}
}

func TestUseFamaGuild(t *testing.T) {
	tests := []struct {
		name               string
		guild              uint16
		level              uint8
		fame, want         int32
		consumed, inMemory bool
	}{
		{"leader", 7, guildLeaderLevel, 50, 150, true, true},
		{"cap", 7, guildLeaderLevel, famaGuildCap - 10, famaGuildCap, true, true},
		{"member", 7, 0, 50, 50, false, true},
		{"no guild", 0, guildLeaderLevel, 0, 0, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			addr, d, w := startCartaServer(t, false)
			c := enterWorldAs(t, addr, "tester")
			defer c.Close()
			drainWaterClient(c)
			runInLoop(t, w, func() {
				e := w.Entity(1)
				e.Guild, e.GuildLevel = tc.guild, tc.level
				if tc.inMemory {
					w.SetGuildFame(tc.guild, tc.fame)
				}
				e.Carry[0] = world.Item{Index: itemFamaGuild}
				d.useEscritura(w, w.Session(1), e, 0)
				if consumed := e.Carry[0].Index == 0; consumed != tc.consumed {
					t.Errorf("consumed = %v", consumed)
				}
				if info, _ := w.GuildInfo(tc.guild); info.Fame != tc.want {
					t.Errorf("fame = %d, want %d", info.Fame, tc.want)
				}
			})
		})
	}
}

func TestItemGuild(t *testing.T) {
	tests := []struct {
		it   world.Item
		want int32
	}{
		{world.Item{Index: 446}, 0},
		{world.Item{Index: 446, Effects: [3]world.Effect{{Effect: efLWordGuild, Value: 7}}}, 7},
		{world.Item{Index: 446, Effects: [3]world.Effect{{Effect: efLWordGuild, Value: 2}, {}, {Effect: efHWordGuild, Value: 1}}}, 258},
	}
	for _, tc := range tests {
		if got := itemGuild(tc.it); got != tc.want {
			t.Errorf("itemGuild(%+v) = %d, want %d", tc.it, got, tc.want)
		}
	}
}

func TestUseGuildBoardWire(t *testing.T) {
	addr, _, w := startCartaServer(t, false)
	c := enterWorldAs(t, addr, "tester")
	defer c.Close()
	runInLoop(t, w, func() {
		w.Entity(1).Carry[0] = world.Item{Index: 446, Effects: [3]world.Effect{{Effect: efHWordGuild, Value: 1}, {Effect: efLWordGuild, Value: 3}}}
	})
	body := protocol.MsgUseItemBody{SourType: world.ItemPlaceCarry, SourPos: 0}
	send(t, c, protocol.MsgUseItem, body.Encode())
	board := expect(t, c, protocol.MsgGuildBoard)
	if binary.LittleEndian.Uint32(board[0:4]) != 259 || binary.LittleEndian.Uint32(board[4:8]) != guildBoardParm {
		t.Errorf("board = %v", board)
	}
	slot := expect(t, c, protocol.MsgSendItem)
	if le16(slot[4:6]) != 446 {
		t.Errorf("scroll not kept: %v", slot)
	}
}
