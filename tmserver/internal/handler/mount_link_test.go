package handler

import (
	"context"
	"encoding/binary"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Damage on a summoned baby mount must reach the owner's mount item
// (LinkMountHp, Server.cpp:4678-4716). Poison drains the pet from 80 to 1.
func TestBabyMountDamageReachesItem(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := New(Config{Log: log, SummonMobs: babyMountSummons()})
	db := babyMountDB(world.Item{}, babyMountItem(2330, 80))
	w := world.New(world.Config{GridDim: 16, Now: func() uint32 { return serverTime }}, log, db, d.Handle)
	poisoned := false
	w.SetTickHandler(10*time.Millisecond, func(w *world.World) {
		w.ForEachMob(func(_ int, e *world.Entity) {
			if !poisoned && e.Clan == summonClan {
				e.Affect[1] = world.Affect{Type: 20, Time: 100}
				poisoned = true
			}
		})
		d.Tick(w)
	})
	w.SetSessionEndHandler(d.SessionEnd)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = w.Serve(ctx, ln); close(done) }()
	defer func() { cancel(); <-done }()
	c := enterWorld(t, ln.Addr().String())
	defer c.Close()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		h, payload, ok := readMaybeHeaderRaw(t, c)
		if !ok || h.Type != protocol.MsgSendItem {
			continue
		}
		place := binary.LittleEndian.Uint16(payload[0:2])
		slot := binary.LittleEndian.Uint16(payload[2:4])
		if place == uint16(world.ItemPlaceEquip) && slot == uint16(mountEquipSlot) {
			if hp := binary.LittleEndian.Uint16(payload[6:8]); hp != 1 {
				t.Fatalf("mount item hp = %d, want 1", hp)
			}
			return
		}
	}
	t.Fatal("mount item HP never followed its poisoned pet")
}
