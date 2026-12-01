package handler

import (
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/level"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestCurandeiro ports CURANDEIRO (_MSG_Quest.cpp:2718-2752): in Armia and at
// x >= 2116 it fills HP and MP; elsewhere in Armia it says "Aproxime-se", and
// outside Armia it answers _NN_OnlyVillage without healing.
func TestCurandeiro(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	var npc int
	runInLoop(t, w, func() {
		npc = w.SpawnMob(npcTemplate(t, "Curandeiro"), 6, 6)
		if npc < world.MaxUser || !isCurandeiroNPC(w.Entity(npc)) {
			t.Fatal("Curandeiro spawn/route failed")
		}
	})
	tests := []struct {
		name     string
		x, y     int16
		wantHeal bool
	}{
		{name: "armia near the healer", x: 2120, y: 2125, wantHeal: true},
		{name: "armia too far west", x: 2105, y: 2125},
		{name: "outside armia", x: 6, y: 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				s, e := w.SessionByName("Hero")
				e.X, e.Y = tt.x, tt.y
				d.refreshScore(e)
				e.HP, e.MP = 1, 1
				msgs := w.SentOfType(s, protocol.MsgMessagePanel)

				d.quest(w, s, protocol.Header{}, protocol.EncodeStandardParm2(int32(npc), 0))

				healed := e.HP == effectiveMaxHP(e) && e.MP == effectiveMaxMP(e)
				if healed != tt.wantHeal {
					t.Errorf("healed = %v (HP %d/%d MP %d/%d), want %v", healed, e.HP, effectiveMaxHP(e), e.MP, effectiveMaxMP(e), tt.wantHeal)
				}
				if w.SentOfType(s, protocol.MsgMessagePanel) == msgs {
					t.Error("no client message sent")
				}
			})
		})
	}
}

// TestGodGovernment ports GODGOVERNMENT (_MSG_Quest.cpp:2566-2596): 100 PvP
// kills buy +20 Chaos Points (capped at 150); fewer kills only get the NPC line.
func TestGodGovernment(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	var npc int
	runInLoop(t, w, func() {
		npc = w.SpawnMob(npcTemplate(t, "GodGovernment"), 6, 6)
		if npc < world.MaxUser || !isGodGovernmentNPC(w.Entity(npc)) {
			t.Fatal("GodGovernment spawn/route failed")
		}
	})
	tests := []struct {
		name              string
		kills, pk         uint8
		wantKills, wantPK uint8
		wantSay           bool
	}{
		{name: "100 kills buy 20 points", kills: 100, pk: 50, wantKills: 0, wantPK: 70},
		{name: "leftover kills kept", kills: 130, pk: 10, wantKills: 30, wantPK: 30},
		{name: "capped at 150", kills: 100, pk: 140, wantKills: 0, wantPK: 150},
		{name: "not enough kills", kills: 99, pk: 50, wantKills: 99, wantPK: 50, wantSay: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				s, e := w.SessionByName("Hero")
				e.CurKill, e.PKPoint, e.Guilty = tt.kills, tt.pk, 0
				says := w.SentOfType(s, protocol.MsgMessageChat)

				d.quest(w, s, protocol.Header{}, protocol.EncodeStandardParm2(int32(npc), 0))

				if e.CurKill != tt.wantKills || e.PKPoint != tt.wantPK {
					t.Errorf("kills/pk = %d/%d, want %d/%d", e.CurKill, e.PKPoint, tt.wantKills, tt.wantPK)
				}
				if said := w.SentOfType(s, protocol.MsgMessageChat) > says; said != tt.wantSay {
					t.Errorf("NPC said = %v, want %v", said, tt.wantSay)
				}
			})
		})
	}
}

// TestLeakyZakum ports ZAKUM (_MSG_Quest.cpp:239-252): the NPC only reports who
// is inside the Zakum castle area.
func TestLeakyZakum(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	runInLoop(t, w, func() {
		npc := w.SpawnMob(npcTemplate(t, "Leaky_Zakum"), 6, 6)
		if npc < world.MaxUser || !isZakumNPC(w.Entity(npc)) {
			t.Fatal("Leaky_Zakum spawn/route failed")
		}
		s, e := w.SessionByName("Hero")
		for _, inside := range []bool{false, true} {
			if inside {
				e.X, e.Y = 2200, 1200
			}
			says := w.SentOfType(s, protocol.MsgMessageChat)
			d.quest(w, s, protocol.Header{}, protocol.EncodeStandardParm2(int32(npc), 0))
			if w.SentOfType(s, protocol.MsgMessageChat) == says {
				t.Errorf("inside=%v: NPC said nothing", inside)
			}
		}
	})
}

// TestMountMaster ports MOUNT_MASTER (_MSG_Quest.cpp:171-237): only a DEAD
// growth mount (2330..2389, HP 0) is treated; confirm 0 quotes the price, a
// confirmed cure charges it and either revives the mount at 20 HP with
// MOUNTLIFE - rand()%3 or, when that reaches 0, destroys it.
func TestMountMaster(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	const mount = 2370
	var npc int
	runInLoop(t, w, func() {
		npc = w.SpawnMob(npcTemplate(t, "M._de_Montaria"), 6, 6)
		if npc < world.MaxUser || !isMountMasterNPC(w.Entity(npc)) {
			t.Fatal("M._de_Montaria spawn/route failed")
		}
		d.itemPrices = map[int]int32{mount: 1000}
		d.itemNames = map[int]string{mount: "Fenrir"}
	})
	dead := func(life uint8) world.Item {
		return world.Item{Index: mount, Effects: [3]world.Effect{{}, {Effect: 1, Value: life}, {Effect: 30, Value: 1}}}
	}
	tests := []struct {
		name     string
		mount    world.Item
		confirm  int32
		coin     int32
		wantCoin int32
		check    func(t *testing.T, it world.Item)
	}{
		{name: "alive mount is refused", mount: world.Item{Index: mount, Effects: [3]world.Effect{{Effect: 100}}}, confirm: 1, coin: 5000, wantCoin: 5000,
			check: func(t *testing.T, it world.Item) {
				if mountHP(it) != 100 {
					t.Errorf("alive mount changed: %+v", it)
				}
			}},
		{name: "quote only", mount: dead(50), confirm: 0, coin: 5000, wantCoin: 5000,
			check: func(t *testing.T, it world.Item) {
				if mountHP(it) != 0 || it.Effects[1].Value != 50 {
					t.Errorf("quote changed the mount: %+v", it)
				}
			}},
		{name: "no money", mount: dead(50), confirm: 1, coin: 999, wantCoin: 999,
			check: func(t *testing.T, it world.Item) {
				if mountHP(it) != 0 {
					t.Errorf("cured without money: %+v", it)
				}
			}},
		{name: "cured", mount: dead(50), confirm: 1, coin: 5000, wantCoin: 4000,
			check: func(t *testing.T, it world.Item) {
				if it.Index != mount || mountHP(it) != 20 || it.Effects[1].Value < 48 || it.Effects[1].Value > 50 || it.Effects[2].Effect != 5 {
					t.Errorf("cured mount = %+v, want HP 20, life 48..50, feed 5", it)
				}
			}},
		{name: "life runs out", mount: dead(0), confirm: 1, coin: 5000, wantCoin: 4000,
			check: func(t *testing.T, it world.Item) {
				if !it.Empty() {
					t.Errorf("failed cure kept the mount: %+v", it)
				}
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				s, e := w.SessionByName("Hero")
				e.Equip[mountEquipSlot] = tt.mount
				e.Coin = tt.coin

				d.quest(w, s, protocol.Header{}, protocol.EncodeStandardParm2(int32(npc), tt.confirm))

				if e.Coin != tt.wantCoin {
					t.Errorf("coin = %d, want %d", e.Coin, tt.wantCoin)
				}
				tt.check(t, e.Equip[mountEquipSlot])
			})
		})
	}
}

// TestArzanDragon ports ARZAN_DRAGON (_MSG_Quest.cpp:1398-1470): 2,000,000 gold
// and the five materials 1721..1725 (10/2/4/1/1) make a Griupan (1726, +0..+3).
func TestArzanDragon(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	var npc int
	runInLoop(t, w, func() {
		npc = w.SpawnMob(npcTemplate(t, "Dragao_de_Azran"), 6, 6)
		if npc < world.MaxUser || !isArzanDragonNPC(w.Entity(npc)) {
			t.Fatal("Dragao_de_Azran spawn/route failed")
		}
	})
	fill := func(e *world.Entity, extra int16) {
		e.Carry = [world.MaxCarry]world.Item{}
		slot := 0
		for x, n := range [5]int{10, 2, 4, 1, 1} {
			for range n {
				e.Carry[slot] = world.Item{Index: int16(1721 + x)}
				slot++
			}
		}
		e.Carry[slot] = world.Item{Index: extra} // a spare 1721 must survive
	}
	count := func(e *world.Entity, idx int16) int {
		n := 0
		for _, it := range e.Carry {
			if it.Index == idx {
				n++
			}
		}
		return n
	}
	tests := []struct {
		name   string
		coin   int32
		drop   int // carry slot to empty (-1 none)
		wantOK bool
	}{
		{name: "makes a griupan", coin: 2000000, drop: -1, wantOK: true},
		{name: "not enough gold", coin: 1999999, drop: -1},
		{name: "missing a material", coin: 2000000, drop: 17},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				s, e := w.SessionByName("Hero")
				fill(e, 1721)
				if tt.drop >= 0 {
					e.Carry[tt.drop] = world.Item{}
				}
				e.Coin = tt.coin

				d.quest(w, s, protocol.Header{}, protocol.EncodeStandardParm2(int32(npc), 1))

				got := count(e, 1726) == 1
				if got != tt.wantOK {
					t.Fatalf("griupan made = %v, want %v", got, tt.wantOK)
				}
				if !tt.wantOK {
					if e.Coin != tt.coin {
						t.Errorf("coin changed on refusal: %d", e.Coin)
					}
					return
				}
				if e.Coin != 0 || count(e, 1721) != 1 || count(e, 1722)+count(e, 1723)+count(e, 1724)+count(e, 1725) != 0 {
					t.Errorf("coin %d, leftovers 1721=%d", e.Coin, count(e, 1721))
				}
				for _, it := range e.Carry {
					if it.Index == 1726 && (it.Effects[0].Effect != 43 || it.Effects[0].Value > 3) {
						t.Errorf("griupan sanc = %+v, want EF_SANC 0..3", it.Effects[0])
					}
				}
			})
		})
	}
}

// TestKingdomBroker ports KINGDOM (_MSG_Quest.cpp:1128-1246): on a weekday, a
// kingdom member pays 16 sapphires to swap the kingdom cape for the neutral one
// and leave the kingdom.
func TestKingdomBroker(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	var npc int
	runInLoop(t, w, func() {
		npc = w.SpawnMob(npcTemplate(t, "Kingdom_Broker"), 6, 6)
		if npc < world.MaxUser || !isKingdomBrokerNPC(w.Entity(npc)) {
			t.Fatal("Kingdom_Broker spawn/route failed")
		}
	})
	monday := time.Date(2026, 11, 23, 12, 0, 0, 0, time.Local)
	sunday := time.Date(2026, 11, 29, 12, 0, 0, 0, time.Local)
	tests := []struct {
		name      string
		now       time.Time
		clan      uint8
		cape      int16
		confirm   int32
		sapphires int
		wantCape  int16
		wantClan  uint8
	}{
		{name: "leaves the kingdom", now: monday, clan: 7, cape: 543, confirm: 1, sapphires: 16, wantCape: 549, wantClan: 0},
		{name: "red cape too", now: monday, clan: 8, cape: 3198, confirm: 1, sapphires: 16, wantCape: 3199, wantClan: 0},
		{name: "weekend", now: sunday, clan: 7, cape: 543, confirm: 1, sapphires: 16, wantCape: 543, wantClan: 7},
		{name: "ask only", now: monday, clan: 7, cape: 543, confirm: 0, sapphires: 16, wantCape: 543, wantClan: 7},
		{name: "not enough sapphires", now: monday, clan: 7, cape: 543, confirm: 1, sapphires: 15, wantCape: 543, wantClan: 7},
		{name: "no kingdom", now: monday, clan: 0, cape: 549, confirm: 1, sapphires: 16, wantCape: 549, wantClan: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				d.now = func() time.Time { return tt.now }
				s, e := w.SessionByName("Hero")
				e.Clan = tt.clan
				e.Equip[capeEquipSlot] = world.Item{Index: tt.cape}
				e.Carry = [world.MaxCarry]world.Item{}
				for i := range tt.sapphires {
					e.Carry[i] = world.Item{Index: sapphireUnit1}
				}

				d.quest(w, s, protocol.Header{}, protocol.EncodeStandardParm2(int32(npc), tt.confirm))

				if e.Equip[capeEquipSlot].Index != tt.wantCape || e.Clan != tt.wantClan {
					t.Errorf("cape/clan = %d/%d, want %d/%d", e.Equip[capeEquipSlot].Index, e.Clan, tt.wantCape, tt.wantClan)
				}
				paid := sapphireValue(e) == 0
				if want := tt.wantCape != tt.cape; paid != want {
					t.Errorf("sapphires paid = %v, want %v", paid, want)
				}
			})
		})
	}
}

// TestMestreHaby ports MESTREHAB (_MSG_Quest.cpp:1746-1894): without armor, 30
// sapphires (or one 3336) return up to 100 allocated points per attribute.
func TestMestreHaby(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, perzenDB(0))
	c := enterWorld(t, addr)
	defer c.Close()
	var npc int
	runInLoop(t, w, func() {
		npc = w.SpawnMob(npcTemplate(t, "Mestre_Haby"), 6, 6)
		if npc < world.MaxUser || !isMestreHabyNPC(w.Entity(npc)) {
			t.Fatal("Mestre_Haby spawn/route failed")
		}
	})
	base := level.BaseStats(0) // TK
	tests := []struct {
		name      string
		confirm   int32
		armor     bool
		sapphires int
		ticket    bool
		wantReset bool
	}{
		{name: "30 sapphires", confirm: 1, sapphires: 30, wantReset: true},
		{name: "ticket 3336", confirm: 1, ticket: true, wantReset: true},
		{name: "ask only", confirm: 0, sapphires: 30},
		{name: "wearing armor", confirm: 1, sapphires: 30, armor: true},
		{name: "29 sapphires", confirm: 1, sapphires: 29},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				s, e := w.SessionByName("Hero")
				e.Class, e.Level, e.ClassMaster = 0, 100, classMasterMortal
				// 150 allocated Str (capped at 100 back), 40 Con (all back).
				e.BaseStr, e.BaseInt, e.BaseDex, e.BaseCon = int16(base[0])+150, int16(base[1]), int16(base[2]), int16(base[3])+40
				for i := 1; i < 8; i++ {
					e.Equip[i] = world.Item{}
				}
				if tt.armor {
					e.Equip[1] = world.Item{Index: 1104}
				}
				e.Carry = [world.MaxCarry]world.Item{}
				for i := range tt.sapphires {
					e.Carry[i] = world.Item{Index: sapphireUnit1}
				}
				if tt.ticket {
					e.Carry[29] = world.Item{Index: mestreHabyTicket}
				}

				d.quest(w, s, protocol.Header{}, protocol.EncodeStandardParm2(int32(npc), tt.confirm))

				reset := e.BaseStr == int16(base[0])+50 && e.BaseCon == int16(base[3])
				if reset != tt.wantReset {
					t.Fatalf("reset = %v (str %d con %d), want %v", reset, e.BaseStr, e.BaseCon, tt.wantReset)
				}
				if !tt.wantReset {
					return
				}
				if want := base[4] + int32(e.Level)*level.IncHP(0); e.BaseMaxHP != want {
					t.Errorf("BaseMaxHP = %d, want %d (Con back at the class base)", e.BaseMaxHP, want)
				}
				if sapphireValue(e) != 0 || e.Carry[29].Index != 0 {
					t.Errorf("payment not taken: sapphires %d ticket %d", sapphireValue(e), e.Carry[29].Index)
				}
			})
		})
	}
}
