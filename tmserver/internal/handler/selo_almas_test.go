package handler

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"sync"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// capsuleDB records capsule calls and answers with the configured outcome.
type capsuleDB struct {
	*fakeDB
	putOK   bool
	putErr  error
	outRes  world.OutCapsuleResult
	info    world.CapsuleInfo
	infoHit bool

	mu      sync.Mutex
	puts    []world.CharacterSave
	outs    []world.CharacterSave
	outIDs  []int32
	outName []string
}

func (db *capsuleDB) PutInCapsule(_ context.Context, save world.CharacterSave) (int32, bool, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.puts = append(db.puts, save)
	return 9, db.putOK, db.putErr
}

func (db *capsuleDB) OutCapsule(_ context.Context, save world.CharacterSave, id int32, name string) (world.OutCapsuleResult, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.outs, db.outIDs, db.outName = append(db.outs, save), append(db.outIDs, id), append(db.outName, name)
	return db.outRes, nil
}

func (db *capsuleDB) CapsuleInfo(context.Context, int32) (world.CapsuleInfo, bool, error) {
	return db.info, db.infoHit, nil
}

func newCapsuleDB(classMaster uint8, seal world.Item) *capsuleDB {
	db := &capsuleDB{fakeDB: perzenDB(0)}
	db.loadResult.ClassMaster = classMaster
	db.loadResult.Carry[0] = seal
	return db
}

// logoutCarry0 returns Carry[0] of the save written at logout.
func logoutCarry0(t *testing.T, db *capsuleDB) world.SavedItem {
	t.Helper()
	save, n := db.lastSavedChar()
	if n == 0 {
		t.Fatal("no save at logout")
	}
	it, _ := savedSlot(save.Carry, 0)
	return it
}

func TestUseSeloAlmasSeals(t *testing.T) {
	db := newCapsuleDB(classMasterSCelestial, world.Item{Index: seloAlmasItem})
	db.putOK = true
	addr, stop := startServerClockVol(t, db, map[int]int{seloAlmasItem: volSeloAlmas})
	defer stop()
	c := enterWorld(t, addr)
	defer c.Close()

	useItemFrame(t, c, 0)
	expect(t, c, protocol.MsgCNFCharacterLogout)
	expect(t, c, protocol.MsgCNFDeleteCharacter)

	db.mu.Lock()
	defer db.mu.Unlock()
	if len(db.puts) != 1 {
		t.Fatalf("PutInCapsule calls = %d, want 1", len(db.puts))
	}
	if it, _ := savedSlot(db.puts[0].Carry, 0); it.Index != 0 {
		t.Errorf("sealed save Carry[0] = %d, want the empty seal consumed", it.Index)
	}
}

func TestUseSeloAlmasRefusals(t *testing.T) {
	tests := []struct {
		name        string
		classMaster uint8
		seal        world.Item
		putErr      error
		wantCalls   int
		wantText    string
	}{
		{name: "not sub-celestial", classMaster: classMasterCelestial, seal: world.Item{Index: seloAlmasItem}, wantText: god2CharOnly},
		{name: "already sealed item", classMaster: classMasterSCelestial, seal: world.Item{Index: seloAlmasItem, Effects: [3]world.Effect{{Effect: 59, Value: 1}}}},
		{name: "db error keeps the seal", classMaster: classMasterSCelestial, seal: world.Item{Index: seloAlmasItem}, putErr: errors.New("down"), wantCalls: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := newCapsuleDB(tt.classMaster, tt.seal)
			db.putErr = tt.putErr
			addr, stop := startServerClockVol(t, db, map[int]int{seloAlmasItem: volSeloAlmas})
			defer stop()
			c := enterWorld(t, addr)
			defer c.Close()

			useItemFrame(t, c, 0)
			if tt.wantText != "" {
				if body := expect(t, c, protocol.MsgMessagePanel); !bytes.Contains(body, []byte(tt.wantText)) {
					t.Errorf("panel = %q, want %q", body, tt.wantText)
				}
			}
			drainRaw(t, c)
			send(t, c, protocol.MsgCharacterLogout, nil)
			expect(t, c, protocol.MsgCNFCharacterLogout)
			db.mu.Lock()
			calls := len(db.puts)
			db.mu.Unlock()
			if calls != tt.wantCalls {
				t.Errorf("PutInCapsule calls = %d, want %d", calls, tt.wantCalls)
			}
			if it := logoutCarry0(t, db); it.Index != seloAlmasItem {
				t.Errorf("logout Carry[0] = %d, want the seal kept", it.Index)
			}
		})
	}
}

func putoutSealFrame(name string) []byte {
	m := protocol.MsgPutoutSealBody{MsgUseItemBody: protocol.MsgUseItemBody{SourType: world.ItemPlaceCarry, SourPos: 0}}
	copy(m.MobName[:], name)
	return m.Encode()
}

func TestPutoutSeal(t *testing.T) {
	sealed := world.Item{Index: seloAlmasItem, Effects: [3]world.Effect{{Effect: 59, Value: 1}, {Effect: 59, Value: 2}}}
	tests := []struct {
		name      string
		item      world.Item
		res       world.OutCapsuleResult
		mobName   string
		wantCalls int
		wantOK    bool
		wantText  string
	}{
		{name: "restores", item: sealed, res: world.OutCapsuleOK, mobName: "Novo", wantCalls: 1, wantOK: true},
		{name: "name taken", item: sealed, res: world.OutCapsuleNameTaken, mobName: "Novo", wantCalls: 1, wantText: cantUseID},
		{name: "no free slot", item: sealed, res: world.OutCapsuleNoSlot, mobName: "Novo", wantCalls: 1, wantText: noticeText[NoticeNoEmptySlot]},
		{name: "invalid name", item: sealed, mobName: "a b"},
		{name: "empty seal", item: world.Item{Index: seloAlmasItem}, mobName: "Novo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := newCapsuleDB(classMasterMortal, tt.item)
			db.outRes = tt.res
			addr, stop := startServerClockVol(t, db, nil)
			defer stop()
			c := enterWorld(t, addr)
			defer c.Close()
			drainRaw(t, c)

			send(t, c, protocol.MsgPutoutSeal, putoutSealFrame(tt.mobName))
			if tt.wantOK {
				expect(t, c, protocol.MsgCNFCharacterLogout)
				expect(t, c, protocol.MsgCNFNewCharacter)
			} else if tt.wantText != "" {
				if body := expect(t, c, protocol.MsgMessagePanel); !bytes.Contains(body, []byte(tt.wantText)) {
					t.Errorf("panel = %q, want %q", body, tt.wantText)
				}
			}
			db.mu.Lock()
			calls := len(db.outs)
			if calls == 1 {
				if db.outIDs[0] != 258 || db.outName[0] != tt.mobName {
					t.Errorf("OutCapsule(id %d, %q), want (258, %q)", db.outIDs[0], db.outName[0], tt.mobName)
				}
				if it, _ := savedSlot(db.outs[0].Carry, 0); it.Index != 0 {
					t.Errorf("caller save Carry[0] = %d, want the seal consumed", it.Index)
				}
			}
			db.mu.Unlock()
			if calls != tt.wantCalls {
				t.Fatalf("OutCapsule calls = %d, want %d", calls, tt.wantCalls)
			}
			if tt.wantOK {
				return
			}
			drainRaw(t, c)
			send(t, c, protocol.MsgCharacterLogout, nil)
			expect(t, c, protocol.MsgCNFCharacterLogout)
			if it := logoutCarry0(t, db); it.Index != seloAlmasItem {
				t.Errorf("logout Carry[0] = %d, want the seal kept", it.Index)
			}
		})
	}
}

func TestCapsuleInfoReply(t *testing.T) {
	db := newCapsuleDB(classMasterMortal, world.Item{})
	db.infoHit = true
	db.info = world.CapsuleInfo{MortalClass: 1, ClassCele: 2, SubClass: 3, LevelCele: 199, LevelSub: 150, Str: 40, ArcanaQuest: 1}
	addr, stop := startServerClockVol(t, db, nil)
	defer stop()
	c := enterWorld(t, addr)
	defer c.Close()
	drainRaw(t, c)

	send(t, c, protocol.MsgCapsuleInfo, protocol.EncodeStandardParm(258))
	body := expect(t, c, protocol.MsgCNFDBCapsuleInfo)
	if len(body) != 64 {
		t.Fatalf("body = %d bytes, want 64", len(body))
	}
	u := func(i int) int32 { return int32(binary.LittleEndian.Uint32(body[4*i:])) }
	// Index, Read, MortalClass, ClassCele, SubClass, LevelCele, LevelSub, For, ..., ArcanaQuest.
	if u(0) != 258 || u(1) != 1 || u(2) != 1 || u(3) != 2 || u(4) != 3 || u(5) != 199 || u(6) != 150 || u(7) != 40 || u(15) != 1 {
		t.Errorf("capsule info body = % x", body)
	}
}
