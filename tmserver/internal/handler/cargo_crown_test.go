package handler

import (
	"context"
	"encoding/binary"
	"io"
	"log/slog"
	"net"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// The crown never moves in or out of the vault (_MSG_TradingItem.cpp:163). The
// player leads the Noatum owner guild, so the login sweep lets them keep it.
func TestCrownStaysOutOfCargoMoves(t *testing.T) {
	tests := []struct {
		name              string
		carry, cargo      int16
		srcPlace, srcSlot int
		dstPlace, dstSlot int
	}{
		{"deposit", itemCrown, 0, world.ItemPlaceCarry, 0, world.ItemPlaceCargo, 0},
		{"withdraw", 0, itemCrown, world.ItemPlaceCargo, 0, world.ItemPlaceCarry, 5},
		{"swap into vault crown", 1100, itemCrown, world.ItemPlaceCarry, 0, world.ItemPlaceCargo, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			db := cargoDB(0, 0, tt.carry, tt.cargo)
			db.loadResult.GuildID, db.loadResult.GuildLevel = 7, guildLeaderLevel
			log := slog.New(slog.NewTextHandler(io.Discard, nil))
			d := New(Config{Log: log})
			d.guildZones[guildNoatum].ChargeGuild = 7
			w := world.New(world.Config{GridDim: 16}, log, db, d.Handle)
			tmpl := make([]byte, 816)
			copy(tmpl[0:16], "CargoGuard")
			tmpl[17], tmpl[92+12] = 2, 2
			binary.LittleEndian.PutUint32(tmpl[92+16:], 100)
			binary.LittleEndian.PutUint32(tmpl[92+24:], 100)
			if id := w.SpawnMob(tmpl, 5, 5); id != cargoGuardID {
				t.Fatalf("cargo guard id = %d", id)
			}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() { _ = w.Serve(ctx, ln); close(done) }()
			defer func() { cancel(); <-done }()
			c := enterWorld(t, ln.Addr().String())
			defer c.Close()
			for {
				if _, _, ok := readMaybe(t, c); !ok {
					break // login packets drained
				}
			}

			tradeItemFrame(t, c, tt.srcPlace, tt.srcSlot, tt.dstPlace, tt.dstSlot, cargoGuardID)
			if ty, _, ok := readMaybe(t, c); ok && ty == protocol.MsgTradingItem {
				t.Error("crown vault move was applied; want it ignored")
			}
		})
	}
}
