package handler

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// serverTime is the fixed server clock for movement tests (so the anti-speedhack
// window is deterministic).
const serverTime = uint32(1_000_000)

// startServerClock is like startServer but installs a controllable clock and
// returns it so tests can simulate tick skew.
func startServerClock(t *testing.T, persist world.Persistence) (string, func(), *atomic.Uint32) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	clock := &atomic.Uint32{}
	clock.Store(serverTime)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := New(Config{Log: log, Now: func() time.Time { return time.Unix(0, 0) }, DropItem: true})
	w := world.New(world.Config{GridDim: 16, Now: clock.Load}, log, persist, d.Handle)
	w.SetSessionEndHandler(d.SessionEnd) // party unlink on disconnect, as in main.go
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = w.Serve(ctx, ln); close(done) }()
	return ln.Addr().String(), func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("server did not stop")
		}
	}, clock
}

// enterWorld logs in and selects+enters the character, leaving the connection in
// USER_PLAY. It drains the CNFAccountLogin and CNFCharacterLogin responses.
func enterWorld(t *testing.T, addr string) net.Conn {
	t.Helper()
	c := enterWorldKeepLogin(t, addr)
	drainLoginNotices(t, c)
	return c
}

// enterWorldKeepLogin is enterWorld without draining the frames that follow
// the login score (affects, pets, Kefra and townspeople panels), for tests
// that assert on them.
func enterWorldKeepLogin(t *testing.T, addr string) net.Conn {
	t.Helper()
	n := claimTestAccount(addr)
	c := &testAccountConn{Conn: dial(t, addr), release: func() { releaseTestAccount(addr, n) }}
	if ty := loginRetry(t, c, testAccountName(n)); ty != protocol.MsgCNFAccountLogin {
		c.Close()
		t.Fatalf("account login failed: %#x", ty)
	}
	var body protocol.MsgCharacterLoginBody
	send(t, c, protocol.MsgCharacterLogin, body.Encode())
	if ty, _ := read(t, c); ty != protocol.MsgCNFCharacterLogin {
		t.Fatalf("character login failed: %#x", ty)
	}
	if ty, _, ok := readMaybe(t, c); ok && ty != protocol.MsgUpdateScore {
		t.Fatalf("post-login frame = %#x, want UpdateScore", ty)
	}
	return c
}

// drainLoginScore consumes the _MSG_UpdateScore the server sends on entering the
// world (enterWorldView) and the login panels up to the _DN_TOWNSPEOPLE line
// that closes them (sendLoginNotices), so gameplay assertions see only their
// own responses.
func drainLoginScore(t *testing.T, c net.Conn) {
	t.Helper()
	if ty, _, ok := readMaybe(t, c); ok && ty != protocol.MsgUpdateScore {
		t.Fatalf("post-login frame = %#x, want UpdateScore", ty)
	}
	drainLoginNotices(t, c)
}

// drainLoginNotices reads up to the closing _DN_TOWNSPEOPLE panel of a login.
func drainLoginNotices(t *testing.T, c net.Conn) {
	t.Helper()
	want := fmt.Sprintf(dnTownspeopleFmt, legacyCitizenDropBonus)
	for {
		ty, payload, ok := readMaybe(t, c)
		if !ok {
			t.Fatal("login ended without the townspeople panel")
		}
		if ty == protocol.MsgMessagePanel && cstr(payload) == want {
			return
		}
	}
}

// readMaybe reads one frame with a short deadline; ok=false on timeout (used to
// assert that NO broadcast happened).
func readMaybe(t *testing.T, c net.Conn) (protocol.Type, []byte, bool) {
	t.Helper()
	for {
		_ = c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		var sz [2]byte
		if _, err := io.ReadFull(c, sz[:]); err != nil {
			return 0, nil, false
		}
		size := int(sz[0]) | int(sz[1])<<8
		buf := make([]byte, size)
		copy(buf, sz[:])
		if _, err := io.ReadFull(c, buf[2:]); err != nil {
			return 0, nil, false
		}
		h, payload, _, err := protocol.Decode(buf)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		// Skip entity-visibility noise (CreateMob/RemoveMob/PKInfo) for gameplay asserts.
		if h.Type == protocol.MsgCreateMob || h.Type == protocol.MsgRemoveMob || h.Type == protocol.MsgPKInfo {
			continue
		}
		return h.Type, payload, true
	}
}

// readMaybeHeader is readMaybe but returns the full header (not just the type), for
// tests that assert HEADER.ID; ok=false on timeout.
func readMaybeHeader(t *testing.T, c net.Conn) (protocol.Header, []byte, bool) {
	t.Helper()
	for {
		_ = c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		var sz [2]byte
		if _, err := io.ReadFull(c, sz[:]); err != nil {
			return protocol.Header{}, nil, false
		}
		buf := make([]byte, int(sz[0])|int(sz[1])<<8)
		copy(buf, sz[:])
		if _, err := io.ReadFull(c, buf[2:]); err != nil {
			return protocol.Header{}, nil, false
		}
		h, payload, _, err := protocol.Decode(buf)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		if h.Type == protocol.MsgCreateMob || h.Type == protocol.MsgRemoveMob || h.Type == protocol.MsgPKInfo {
			continue
		}
		return h, payload, true
	}
}

// readMaybeRaw is readMaybe without the CreateMob/RemoveMob skip, for tests that
// assert on a visibility packet directly (e.g. the guild tag refresh).
func readMaybeRaw(t *testing.T, c net.Conn) (protocol.Type, []byte, bool) {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	var sz [2]byte
	if _, err := io.ReadFull(c, sz[:]); err != nil {
		return 0, nil, false
	}
	buf := make([]byte, int(sz[0])|int(sz[1])<<8)
	copy(buf, sz[:])
	if _, err := io.ReadFull(c, buf[2:]); err != nil {
		return 0, nil, false
	}
	h, payload, _, err := protocol.Decode(buf)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	return h.Type, payload, true
}

func actionFrame(t *testing.T, c net.Conn, tick uint32, target int16) {
	t.Helper()
	body := protocol.MsgActionBody{PosX: 5, PosY: 5, Effect: 0, Speed: 30, TargetX: target, TargetY: target}
	copy(body.Route[:], []byte{1, 2, 3})
	actionFrameBody(t, c, tick, protocol.MsgAction, body)
}

func actionFrameBody(t *testing.T, c net.Conn, tick uint32, ty protocol.Type, body protocol.MsgActionBody) {
	t.Helper()
	wire, err := protocol.Encode(protocol.Header{Type: ty, ClientTick: tick}, body.Encode(), 9)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write(wire); err != nil {
		t.Fatal(err)
	}
}

func movementDB() *fakeDB {
	db := newDB()
	db.loadResult = world.CharacterState{Slot: 0, Name: "Hero", X: 5, Y: 5, HP: 1000, MaxHP: 1000}
	return db
}

func illusionDB() *fakeDB {
	db := newDB()
	db.loadResult = world.CharacterState{
		Slot: 0, Name: "Hero", Class: 3, X: 5, Y: 5,
		HP: 1000, MaxHP: 1000, MP: 100, MaxMP: 100,
		LearnedSkill: 2,
	}
	return db
}

func TestMoveBroadcastToInView(t *testing.T) {
	addr, stop, _ := startServerClock(t, movementDB())
	defer stop()

	mover := enterWorld(t, addr) // conn 0
	defer mover.Close()
	watcher := enterWorld(t, addr) // conn 1, in view
	defer watcher.Close()

	actionFrame(t, mover, serverTime, 6)

	ty, payload, ok := readMaybe(t, watcher)
	if !ok || ty != protocol.MsgAction {
		t.Fatalf("watcher got %#x ok=%v, want broadcast MsgAction", ty, ok)
	}
	var got protocol.MsgActionBody
	if err := got.Decode(payload); err != nil {
		t.Fatal(err)
	}
	if got.TargetX != 6 || got.Route[0] != 1 {
		t.Errorf("broadcast route mismatch: %+v", got)
	}
	// The mover does not receive its own movement.
	if _, _, ok := readMaybe(t, mover); ok {
		t.Errorf("mover should not receive its own action")
	}
}

func TestBootAutoWalkDroppedAndCorrected(t *testing.T) {
	addr, stop, _ := startServerClock(t, movementDB())
	defer stop()

	mover := enterWorld(t, addr)
	defer mover.Close()
	watcher := enterWorld(t, addr)
	defer watcher.Close()

	body := protocol.MsgActionBody{PosX: 5, PosY: 5, Effect: 0, Speed: 2, TargetX: 1, TargetY: 1}
	copy(body.Route[:], []byte{49, 49, 49, 49})
	actionFrameBody(t, mover, serverTime, protocol.MsgAction, body)

	ty, payload, ok := readMaybe(t, mover)
	if !ok || ty != protocol.MsgAction3 {
		t.Fatalf("mover got %#x ok=%v, want correction MsgAction3", ty, ok)
	}
	var correction protocol.MsgActionBody
	if err := correction.Decode(payload); err != nil {
		t.Fatal(err)
	}
	if correction.PosX != 5 || correction.PosY != 5 || correction.TargetX != 5 || correction.TargetY != 5 || correction.Effect != 1 {
		t.Fatalf("correction = %+v, want self teleport at 5,5", correction)
	}
	if ty, _, ok = readMaybe(t, watcher); ok {
		t.Fatalf("watcher got %#x, want no broadcast for dropped boot auto-walk", ty)
	}
}

func TestMoveSpeedhackDropped(t *testing.T) {
	addr, stop, _ := startServerClock(t, movementDB())
	defer stop()
	mover := enterWorld(t, addr)
	defer mover.Close()
	watcher := enterWorld(t, addr)
	defer watcher.Close()

	// movetime far in the future (> now + 15000) ⇒ crack error, no broadcast.
	actionFrame(t, mover, serverTime+20000, 6)
	if ty, _, ok := readMaybe(t, watcher); ok {
		t.Errorf("watcher received %#x; speedhack action should be dropped", ty)
	}
}

func TestMoveOutOfBoundsDropped(t *testing.T) {
	addr, stop, _ := startServerClock(t, movementDB())
	defer stop()
	mover := enterWorld(t, addr)
	defer mover.Close()
	watcher := enterWorld(t, addr)
	defer watcher.Close()

	// TargetX=99 is outside the dim-16 grid ⇒ rejected, no broadcast.
	actionFrame(t, mover, serverTime, 99)
	if ty, _, ok := readMaybe(t, watcher); ok {
		t.Errorf("watcher received %#x; out-of-bounds action should be dropped", ty)
	}
}

// TestMoveGuards covers _MSG_Action.cpp:138-175 without the crack counting (owner
// decision 10/12): the speed is cut to the server's move tier before the relay,
// a second stop in a row is dropped, and a jump past the view grid is refused
// (past twice it the mover gets an Action3 back to the server position).
func TestMoveGuards(t *testing.T) {
	addr, stop, _ := startServerClock(t, movementDB())
	defer stop()
	mover := enterWorld(t, addr)
	defer mover.Close()
	watcher := enterWorld(t, addr)
	defer watcher.Close()

	actionFrame(t, mover, serverTime, 6) // Speed 30, bare tier 2
	ty, payload, ok := readMaybe(t, watcher)
	var got protocol.MsgActionBody
	if !ok || ty != protocol.MsgAction || got.Decode(payload) != nil || got.Speed != 2 {
		t.Fatalf("relay = %#x speed %d ok=%v, want MsgAction at speed 2", ty, got.Speed, ok)
	}

	stopAt := func(x int16) {
		actionFrameBody(t, mover, serverTime, protocol.MsgAction2, protocol.MsgActionBody{PosX: 6, PosY: 6, Speed: 2, TargetX: x, TargetY: 6})
	}
	stopAt(7)
	if ty, _, ok := readMaybe(t, watcher); !ok || ty != protocol.MsgAction2 {
		t.Fatalf("first stop: watcher got %#x ok=%v, want MsgAction2", ty, ok)
	}
	stopAt(8)
	if ty, _, ok := readMaybe(t, watcher); ok {
		t.Fatalf("second stop in a row relayed as %#x; want dropped", ty)
	}
}

func TestMoveFarJumpSnapsBack(t *testing.T) {
	addr, stop, _ := startServerClock(t, movementDB())
	defer stop()
	c := enterWorld(t, addr)
	defer c.Close()

	// 75 cells from (5,5): past twice VIEWGRID. The jump guard runs before the
	// grid bounds check, like the legacy.
	actionFrame(t, c, serverTime, 80)
	p, _ := readUntil(t, c, protocol.MsgAction3)
	var back protocol.MsgActionBody
	if err := back.Decode(p); err != nil || back.TargetX != 5 || back.TargetY != 5 || back.Speed != 6 {
		t.Fatalf("snap-back = %+v (err %v), want Action3 to (5,5) at speed 6", back, err)
	}
}

func TestIllusionActionEchoesAndSyncsMP(t *testing.T) {
	addr, stop, _ := startServerClock(t, illusionDB())
	defer stop()

	mover := enterWorld(t, addr)
	defer mover.Close()
	watcher := enterWorld(t, addr)
	defer watcher.Close()

	body := protocol.MsgActionBody{PosX: 5, PosY: 5, Effect: 0, Speed: 6, TargetX: 6, TargetY: 6}
	actionFrameBody(t, mover, serverTime, protocol.MsgAction3, body)

	ty, payload, ok := readMaybe(t, watcher)
	if !ok || ty != protocol.MsgAction3 {
		t.Fatalf("watcher got %#x ok=%v, want broadcast MsgAction3", ty, ok)
	}
	var seen protocol.MsgActionBody
	if err := seen.Decode(payload); err != nil {
		t.Fatal(err)
	}
	if seen.TargetX != 6 || seen.TargetY != 6 {
		t.Fatalf("watcher action = %+v, want target 6,6", seen)
	}

	ty, payload, ok = readMaybe(t, mover)
	if !ok || ty != protocol.MsgAction3 {
		t.Fatalf("mover got %#x ok=%v, want self MsgAction3 echo", ty, ok)
	}
	var echoed protocol.MsgActionBody
	if err := echoed.Decode(payload); err != nil {
		t.Fatal(err)
	}
	if echoed.TargetX != 6 || echoed.TargetY != 6 {
		t.Fatalf("echo action = %+v, want target 6,6", echoed)
	}

	ty, payload, ok = readMaybe(t, mover)
	if !ok || ty != protocol.MsgSetHpMp {
		t.Fatalf("mover got %#x ok=%v, want SetHpMp after illusion", ty, ok)
	}
	_, mp, _, reqMP := setHpMpFields(t, payload)
	if mp != 55 || reqMP != 55 {
		t.Fatalf("MP/ReqMP after illusion = %d/%d, want 55/55", mp, reqMP)
	}
}

func TestIllusionBlocksImmediateNormalAction(t *testing.T) {
	addr, stop, _ := startServerClock(t, illusionDB())
	defer stop()

	mover := enterWorld(t, addr)
	defer mover.Close()
	watcher := enterWorld(t, addr)
	defer watcher.Close()

	illusion := protocol.MsgActionBody{PosX: 5, PosY: 5, Effect: 0, Speed: 6, TargetX: 6, TargetY: 6}
	actionFrameBody(t, mover, serverTime, protocol.MsgAction3, illusion)
	if ty, _, ok := readMaybe(t, watcher); !ok || ty != protocol.MsgAction3 {
		t.Fatalf("watcher got %#x ok=%v, want initial MsgAction3", ty, ok)
	}
	if ty, _, ok := readMaybe(t, mover); !ok || ty != protocol.MsgAction3 {
		t.Fatalf("mover got %#x ok=%v, want self MsgAction3 echo", ty, ok)
	}
	if ty, _, ok := readMaybe(t, mover); !ok || ty != protocol.MsgSetHpMp {
		t.Fatalf("mover got %#x ok=%v, want SetHpMp after illusion", ty, ok)
	}

	tooSoon := protocol.MsgActionBody{PosX: 6, PosY: 6, Effect: 0, Speed: 6, TargetX: 7, TargetY: 7}
	actionFrameBody(t, mover, serverTime+100, protocol.MsgAction, tooSoon)
	if ty, _, ok := readMaybe(t, watcher); ok {
		t.Fatalf("watcher got %#x, want no broadcast before 900ms illusion cadence", ty)
	}

	allowed := protocol.MsgActionBody{PosX: 6, PosY: 6, Effect: 0, Speed: 6, TargetX: 7, TargetY: 7}
	actionFrameBody(t, mover, serverTime+900, protocol.MsgAction, allowed)
	if ty, _, ok := readMaybe(t, watcher); !ok || ty != protocol.MsgAction {
		t.Fatalf("watcher got %#x ok=%v, want normal MsgAction after 900ms", ty, ok)
	}
}

func TestMotionBroadcast(t *testing.T) {
	addr, stop, _ := startServerClock(t, movementDB())
	defer stop()
	mover := enterWorld(t, addr)
	defer mover.Close()
	watcher := enterWorld(t, addr)
	defer watcher.Close()

	send(t, mover, protocol.MsgMotion, []byte{3, 0, 0, 0})
	if ty, _, ok := readMaybe(t, watcher); !ok || ty != protocol.MsgMotion {
		t.Errorf("watcher got %#x ok=%v, want MsgMotion broadcast", ty, ok)
	}
}
