package handler

import (
	"bytes"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// The shipped gameconfig.txt has "DropItem 0": the legacy ignores the request
// (_MSG_DropItem.cpp:52) and the item stays in the bag.
func TestDropDisabledByDefault(t *testing.T) {
	addr, _, w, _ := startKefraServer(t, itemDB(1100))
	c := enterWorld(t, addr)
	defer c.Close()
	drainRaw(t, c)

	dropFrame(t, c, 0, 5, 5)
	if ty, _, ok := readMaybe(t, c); ok {
		t.Errorf("disabled drop answered %#x", ty)
	}
	runInLoop(t, w, func() {
		if _, e := w.SessionByName("Hero"); e.Carry[0].Index != 1100 || w.GroundItemAt(5, 5) != nil {
			t.Errorf("carry %d, floor %v: item must stay in the bag", e.Carry[0].Index, w.GroundItemAt(5, 5))
		}
	})
}

// The city flag (item 3145) is sent when it comes into view and removed when it
// leaves (SendFunc.cpp:710-725, 835-880), dressed with the zone owner and its
// victories (GetFunc.cpp:1344-1357).
func TestGuildFlagView(t *testing.T) {
	const farX, nearX, y = 2060, 2125, 2110
	db := perzenDB(0)
	db.loadResult.X, db.loadResult.Y = farX, y
	addr, d, w, _ := startKefraServer(t, db)
	c := enterWorld(t, addr)
	defer c.Close()
	drainRaw(t, c)

	var flag int
	collect := func(act func(s *world.Session, e *world.Entity)) (created, removed [][]byte) {
		runInLoop(t, w, func() { act(w.SessionByName("Hero")) })
		for {
			ty, body, ok := readMaybe(t, c)
			if !ok {
				return created, removed
			}
			switch ty {
			case protocol.MsgCreateItem:
				created = append(created, body)
			case protocol.MsgDecayItem:
				removed = append(removed, body)
			}
		}
	}
	walk := func(x int16) func(*world.Session, *world.Entity) {
		return func(s *world.Session, e *world.Entity) {
			oldX, oldY := e.X, e.Y
			w.SetEntityPos(e.ID, x, y)
			d.moveMulticast(w, s.Conn, oldX, oldY, protocol.MsgAction, nil)
		}
	}

	created, _ := collect(func(*world.Session, *world.Entity) {
		d.guildZones[0] = world.GuildZone{Zone: 0, ChargeGuild: 0x0301, Victory: 2}
		flag = w.SeedWorldItem(world.Item{Index: 3145}, 2131, 2114, world.StateOpen)
		w.GroundItem(flag).Rotate = 1
	})
	if len(created) != 0 {
		t.Fatalf("seeding sent %d items", len(created))
	}

	// GridX, GridY, ItemID, Item(index + effects 56/57), Rotate, State, Height, Create.
	wire := uint16(world.GroundItemIDOffset + 1)
	want := []byte{
		0x53, 0x08, 0x42, 0x08, 0, 0, 0x4B, 0x0C, 56, 3, 57, 1, 0, 0, 1, 2, 52, 0, 0, 0,
	}
	check := func(name string, got [][]byte) {
		if flag == 0 || len(got) != 1 {
			t.Fatalf("%s: %d CreateItem, want 1", name, len(got))
		}
		wire = uint16(world.GroundItemIDOffset + flag)
		want[4], want[5] = byte(wire), byte(wire>>8)
		if !bytes.Equal(got[0], want) {
			t.Errorf("%s: body % x, want % x", name, got[0], want)
		}
	}

	created, _ = collect(walk(nearX))
	check("walking into view", created)

	created, removed := collect(walk(nearX + 1))
	if len(created)+len(removed) != 0 {
		t.Errorf("moving within view resent the flag: %d/%d", len(created), len(removed))
	}

	_, removed = collect(walk(farX))
	if len(removed) != 1 || le16(removed[0][0:2]) != wire {
		t.Errorf("leaving view: removed %v, want item %d", removed, wire)
	}

	created, _ = collect(func(s *world.Session, e *world.Entity) {
		w.SetEntityPos(e.ID, nearX, y)
		d.enterWorldView(w, s)
	})
	check("entering the world", created)
}

// Gate states follow the legacy timers: boot locks the key gates (EF_KEYID 1-14,
// Server.cpp:7961-7985) and reopens coliseum doors 12-13 (Server.cpp:8001);
// the minute timer relocks an open key gate from the 18th object on after one
// skipped minute (ProcessSecMinTimer.cpp:2650-2710); the guild war opens and
// locks the arena doors 1-12 (SetArenaDoor, Server.cpp:6563).
func TestGateStates(t *testing.T) {
	const x, y = 2125, 2110
	db := perzenDB(0)
	db.loadResult.X, db.loadResult.Y = x, y
	addr, d, w, _ := startKefraServer(t, db)
	c := enterWorld(t, addr)
	defer c.Close()
	drainRaw(t, c)

	d.itemEffects = map[int][]content.BaseEffect{471: {{Eff: efKeyID, Val: 9}}, 773: {{Eff: efKeyID, Val: 15}}}
	collect := func(act func()) map[protocol.Type][][]byte {
		runInLoop(t, w, act)
		got := map[protocol.Type][][]byte{}
		for {
			ty, body, ok := readMaybe(t, c)
			if !ok {
				return got
			}
			got[ty] = append(got[ty], body)
		}
	}
	state := func(id int) int16 { return w.GroundItem(id).State }

	collect(func() {
		for i := 1; i <= 19; i++ {
			w.SeedWorldItem(world.Item{Index: 471}, x+int16(i%5), y, world.StateOpen)
		}
		w.SeedWorldItem(world.Item{Index: 773}, x, y+1, world.StateOpen) // 20: castle key, never relocked
		w.SeedWorldItem(world.Item{Index: 746}, x, y+2, world.StateOpen) // 21: no key
		d.InitGates(w)
	})
	runInLoop(t, w, func() {
		for id, want := range map[int]int16{1: 3, 11: 3, 12: 3, 13: 1, 14: 1, 15: 3, 19: 3, 20: 1, 21: 1} {
			if got := state(id); got != want {
				t.Errorf("boot: gate %d state %d, want %d", id, got, want)
			}
		}
	})

	got := collect(func() {
		w.GroundItem(19).State = world.StateOpen
		d.tickCount = weatherTickPeriod
		d.relockGates(w)
	})
	if n := len(got[protocol.MsgCreateItem]); n != 0 || state(19) != world.StateOpen {
		t.Fatalf("first minute: %d CreateItem, state %d: the legacy skips one minute", n, state(19))
	}
	got = collect(func() { d.relockGates(w) })
	if cr := got[protocol.MsgCreateItem]; len(cr) != 1 || le16(cr[0][4:6]) != world.GroundItemIDOffset+19 || cr[0][15] != 3 || cr[0][16] != createItemHeight {
		t.Fatalf("second minute: CreateItem %x, want gate 19 locked", cr)
	}
	if state(13) != world.StateOpen || state(14) != world.StateOpen || state(20) != world.StateOpen {
		t.Error("relock touched a gate outside its range")
	}

	got = collect(func() { d.setDoors(w, arenaDoors[:], world.StateOpen) })
	if n := len(got[protocol.MsgUpdateItem]); n != 12 || state(1) != 1 || state(11) != 1 || state(15) != 3 {
		t.Errorf("arena open: %d UpdateItem, states 1=%d 11=%d 15=%d", n, state(1), state(11), state(15))
	}
	got = collect(func() { d.setDoors(w, arenaDoors[:], world.StateLocked) })
	if n := len(got[protocol.MsgCreateItem]); n != 12 || state(12) != 3 || state(13) != 1 {
		t.Errorf("arena lock: %d CreateItem, states 12=%d 13=%d", n, state(12), state(13))
	}
}

// A dropped item stays 90 decay passes (one per second, ProcessSecTimer every
// second tick) and is then removed for everyone in view (ProcessDecayItem,
// Server.cpp:9292). Item 1727 never decays; static world objects are skipped.
func TestGroundItemDecay(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, itemDB(1100))
	c := enterWorld(t, addr)
	defer c.Close()
	drainRaw(t, c)

	var keep, gate int
	runInLoop(t, w, func() {
		gate = w.SeedWorldItem(world.Item{Index: 471}, 6, 6, world.StateOpen)
		d.cfg.DropItem = true
	})
	dropFrame(t, c, 0, 5, 5)
	expect(t, c, protocol.MsgCNFDropItem)
	runInLoop(t, w, func() {
		keep = d.dropToGround(w, world.Item{Index: 1727}, 7, 7, 0)
		for i := 0; i < groundItemDecay; i++ {
			d.decayGroundItems(w)
		}
	})
	drainRaw(t, c)
	runInLoop(t, w, func() {
		if w.GroundItemAt(5, 5) == nil {
			t.Error("item decayed before its 90 passes")
		}
		d.decayGroundItems(w)
	})
	body := expect(t, c, protocol.MsgDecayItem)
	runInLoop(t, w, func() {
		if gi := w.GroundItemAt(5, 5); gi != nil {
			t.Errorf("item %d still on the floor", gi.ID)
		}
		if w.GroundItem(keep) == nil || w.GroundItem(gate) == nil {
			t.Error("item 1727 or the gate decayed")
		}
	})
	if id := le16(body); id == uint16(world.GroundItemIDOffset+keep) || id == uint16(world.GroundItemIDOffset+gate) {
		t.Errorf("decayed %d", id)
	}
}

// A drop on a taken cell moves to the first free cell of the 3x3 around it, row
// by row (GetEmptyItemGrid, GetFunc.cpp:2002); with all nine taken the legacy
// refuses with _NN_Cant_Drop_Here (_MSG_DropItem.cpp:63-67) and the item stays in the bag.
func TestDropFindsFreeCell(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, itemDB(1100))
	c := enterWorld(t, addr)
	defer c.Close()
	drainRaw(t, c)

	runInLoop(t, w, func() {
		d.cfg.DropItem = true
		w.CreateGroundItem(world.Item{Index: 400}, 5, 5)
	})
	dropFrame(t, c, 0, 5, 5)
	p, _ := readUntil(t, c, protocol.MsgCNFDropItem)
	var cnf protocol.MsgDropItemBody
	if err := cnf.Decode(p); err != nil || cnf.SourType != world.ItemPlaceCarry || cnf.SourPos != 0 || cnf.GridX != 4 || cnf.GridY != 4 {
		t.Fatalf("CNFDropItem = %+v (err %v), want carry slot 0 at the chosen cell (4,4)", cnf, err)
	}
	runInLoop(t, w, func() {
		if gi := w.GroundItemAt(4, 4); gi == nil || gi.Item.Index != 1100 {
			t.Fatalf("drop on a taken cell: (4,4) holds %v, want item 1100", gi)
		}
		_, e := w.SessionByName("Hero")
		e.Carry[0] = world.Item{Index: 1100}
		for y := int16(4); y <= 6; y++ {
			for x := int16(4); x <= 6; x++ {
				if w.GroundItemAt(x, y) == nil {
					w.CreateGroundItem(world.Item{Index: 400}, x, y)
				}
			}
		}
	})
	drainRaw(t, c)
	dropFrame(t, c, 0, 5, 5)
	expectPanel(t, c, noticeText[NoticeCantDropHere])
	runInLoop(t, w, func() {
		if _, e := w.SessionByName("Hero"); e.Carry[0].Index != 1100 {
			t.Error("refused drop took the item from the bag")
		}
	})
}

// The client drops from the cargo window with SourType 2 (TMFieldScene.cpp
// DropItem) and the legacy accepts it (_MSG_DropItem.cpp:85-96): the cargo slot
// empties and the confirm names the cargo grid.
func TestDropFromCargo(t *testing.T) {
	db := itemDB(0)
	db.accounts["tester"].cargo.Items[3] = world.Item{Index: 1100}
	addr, d, w, _ := startKefraServer(t, db)
	c := enterWorld(t, addr)
	defer c.Close()
	drainRaw(t, c)
	runInLoop(t, w, func() { d.cfg.DropItem = true })

	body := protocol.MsgDropItemBody{SourType: world.ItemPlaceCargo, SourPos: 3, GridX: 5, GridY: 5}
	send(t, c, protocol.MsgDropItem, body.Encode())
	p, _ := readUntil(t, c, protocol.MsgCNFDropItem)
	var cnf protocol.MsgDropItemBody
	if err := cnf.Decode(p); err != nil || cnf.SourType != world.ItemPlaceCargo || cnf.SourPos != 3 || cnf.GridX != 5 || cnf.GridY != 5 {
		t.Fatalf("CNFDropItem = %+v (err %v), want cargo slot 3 at (5,5)", cnf, err)
	}
	runInLoop(t, w, func() {
		s, _ := w.SessionByName("Hero")
		if got := w.Cargo(s.AccountID).Items[3]; !got.Empty() {
			t.Errorf("cargo slot 3 = %v after the drop, want empty", got)
		}
		if gi := w.GroundItemAt(5, 5); gi == nil || gi.Item.Index != 1100 {
			t.Errorf("ground (5,5) holds %v, want item 1100", gi)
		}
	})
}
