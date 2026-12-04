package handler

import (
	"encoding/binary"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

const (
	taxShopItem = int16(1100)
	armia       = 0
	noatum      = 4
)

func taxShopTemplate() []byte {
	b := make([]byte, 816)
	copy(b[0:16], "ShopKeeper")
	b[17] = 1                                     // MOB.Merchant: plain shop
	binary.LittleEndian.PutUint32(b[92+16:], 100) // MaxHp
	binary.LittleEndian.PutUint32(b[92+24:], 100) // Hp
	binary.LittleEndian.PutUint16(b[268:], uint16(taxShopItem))
	return b
}

func shopBody(npc, a, b int) []byte {
	body := make([]byte, 12)
	binary.LittleEndian.PutUint16(body[0:2], uint16(npc))
	binary.LittleEndian.PutUint16(body[2:4], uint16(a))
	binary.LittleEndian.PutUint16(body[4:6], uint16(b))
	return body
}

// startCityTax puts a rich player and an NPC shop inside Armia.
func startCityTax(t *testing.T) (*Dispatcher, *world.World, int) {
	t.Helper()
	db := perzenDB(0)
	db.loadResult.X, db.loadResult.Y, db.loadResult.Coin = 2090, 2093, 1_000_000
	addr, d, w, _ := startKefraServer(t, db)
	c := enterWorld(t, addr)
	t.Cleanup(func() { c.Close() })
	var npc int
	runInLoop(t, w, func() {
		_, e := w.SessionByName("Hero")
		w.SetEntityPos(e.ID, 2090, 2093)
		npc = w.SpawnMob(taxShopTemplate(), 2092, 2093)
		d.itemPrices = map[int]int32{int(taxShopItem): 1000}
		d.guildStateLoad = true
	})
	return d, w, npc
}

func TestCityTaxDefaultsToFivePercent(t *testing.T) {
	d := New(Config{})
	for zone, z := range d.guildZones {
		if z.Zone != zone || z.CityTax != 5 {
			t.Errorf("zone %d = %+v, want CityTax 5", zone, z)
		}
	}
}

func TestCityTaxOnShopBuy(t *testing.T) {
	d, w, npc := startCityTax(t)
	for _, tt := range []struct {
		name                       string
		tax                        uint8
		guild, charge              uint16
		loaded                     bool
		price                      int32
		armiaVault, noatumVaultAdd int64
	}{
		{"taxed", 10, 0, 0, true, 1100, 25, 50},
		{"owner guild pays 70%", 10, 7, 7, true, 770, 25, 50},
		{"other guild pays full", 10, 8, 7, true, 1100, 25, 50},
		{"no tax", 0, 0, 0, true, 1000, 0, 0},
		{"legacy: 30% is not applied", 30, 0, 0, true, 1000, 0, 0},
		{"zones not loaded: no credit", 10, 0, 0, false, 1100, 0, 0},
	} {
		runInLoop(t, w, func() {
			s, e := w.SessionByName("Hero")
			for i := range d.guildZones {
				d.guildZones[i] = world.GuildZone{Zone: i, CityTax: tt.tax}
			}
			d.guildZones[armia].ChargeGuild = tt.charge
			d.guildStateLoad = tt.loaded
			e.Guild, e.Coin, e.Carry[3] = tt.guild, 5000, world.Item{}
			d.buy(w, s, protocol.Header{}, shopBody(npc, 0, 3))
			if got := 5000 - e.Coin; got != tt.price {
				t.Errorf("%s: paid %d, want %d", tt.name, got, tt.price)
			}
			if a, n := d.guildZones[armia].TaxVault, d.guildZones[noatum].TaxVault; a != tt.armiaVault || n != tt.noatumVaultAdd {
				t.Errorf("%s: vaults armia %d noatum %d, want %d %d", tt.name, a, n, tt.armiaVault, tt.noatumVaultAdd)
			}
		})
	}
	// The tax counts against the player's gold.
	runInLoop(t, w, func() {
		s, e := w.SessionByName("Hero")
		d.guildZones[armia].CityTax = 10
		e.Coin, e.Carry[3] = 1099, world.Item{}
		d.buy(w, s, protocol.Header{}, shopBody(npc, 0, 3))
		if e.Coin != 1099 || e.Carry[3].Index != 0 {
			t.Errorf("underfunded buy: coin %d item %d", e.Coin, e.Carry[3].Index)
		}
	})
}

func TestCityTaxOnShopSell(t *testing.T) {
	d, w, npc := startCityTax(t)
	runInLoop(t, w, func() {
		s, e := w.SessionByName("Hero")
		d.guildZones[armia].CityTax = 10
		e.Coin, e.Carry[3] = 100, world.Item{Index: taxShopItem}
		d.sell(w, s, protocol.Header{}, shopBody(npc, 1, 3))
		// 1000/4 = 250, minus 10% = 225; each vault takes (250-225)/2/2 = 6.
		if e.Coin != 325 {
			t.Errorf("coin = %d, want 325", e.Coin)
		}
		if a, n := d.guildZones[armia].TaxVault, d.guildZones[noatum].TaxVault; a != 6 || n != 6 {
			t.Errorf("vaults armia %d noatum %d, want 6 6", a, n)
		}
		e.Coin, e.Carry[3] = 1_999_999_900, world.Item{Index: taxShopItem}
		d.sell(w, s, protocol.Header{}, shopBody(npc, 1, 3))
		if e.Coin != 2_000_000_000 {
			t.Errorf("coin = %d, want the 2e9 cap", e.Coin)
		}
	})
}

func TestCityTaxOnPaidTeleport(t *testing.T) {
	d, w, _ := startCityTax(t)
	runInLoop(t, w, func() {
		s, e := w.SessionByName("Hero")
		w.SetEntityPos(e.ID, 2457, 2017) // Erion to Noatum, 700 gold
		e.Coin = 1000
		d.guildZones[noatum].Clan = 7 // owned Noatum, so kingdomless players pay
		d.reqTeleport(w, s, protocol.Header{}, nil)
		if e.Coin != 300 || d.guildZones[noatum].TaxVault != 350 {
			t.Errorf("coin %d noatum vault %d, want 300 350", e.Coin, d.guildZones[noatum].TaxVault)
		}
	})
}

func TestCityTaxVaultCapAndFlush(t *testing.T) {
	d, w, _ := startCityTax(t)
	runInLoop(t, w, func() {
		d.guildZones[armia].TaxVault = cityTaxVaultCap
		d.creditCityTax(armia, 10)
		if d.guildZones[armia].TaxVault != cityTaxVaultCap || d.taxDirty {
			t.Errorf("full vault: %d dirty %v", d.guildZones[armia].TaxVault, d.taxDirty)
		}
		d.creditCityTax(noatum, 10)
		d.creditCityTax(-1, 10)
		if !d.taxDirty {
			t.Fatal("credit did not mark the zones for saving")
		}
		d.tickCount = weatherTickPeriod
		d.tickCityTaxSave(w)
		if d.taxDirty {
			t.Error("zones still dirty after the minute tick")
		}
	})
}

func TestCityTaxInShopList(t *testing.T) {
	db := perzenDB(0)
	db.loadResult.X, db.loadResult.Y = 2090, 2093
	addr, d, w, _ := startKefraServer(t, db)
	c := enterWorld(t, addr)
	defer c.Close()
	var npc int
	runInLoop(t, w, func() {
		npc = w.SpawnMob(taxShopTemplate(), 2092, 2093)
		d.guildZones[armia].CityTax = 12
	})
	send(t, c, protocol.MsgREQShopList, binary.LittleEndian.AppendUint16(nil, uint16(npc)))
	body := expect(t, c, protocol.MsgShopList)
	if tax := binary.LittleEndian.Uint32(body[220:224]); tax != 12 {
		t.Errorf("shop list tax = %d, want 12", tax)
	}
}

func TestCityTaxOnPersonalShop(t *testing.T) {
	const sellItem = int16(1030)
	const price = int32(200_000)
	addr, d, w, _ := startKefraServer(t, autotradeDB(sellItem))
	seller := enterWorldAs(t, addr, "tester")
	defer seller.Close()
	buyer := enterWorldAs(t, addr, "tradeb")
	defer buyer.Close()
	runInLoop(t, w, func() {
		d.guildStateLoad = true
		d.guildZones[armia].CityTax = 10
	})
	send(t, seller, protocol.MsgSendAutoTrade, openShopPayload("Loja", sellItem, 0, price))
	readUntil(t, seller, protocol.MsgSendAutoTrade)
	send(t, buyer, protocol.MsgReqBuy, reqBuyPayload(1, 0, sellItem, price, 10))
	readUntil(t, seller, protocol.MsgUpdateCargoCoin)
	runInLoop(t, w, func() {
		// Legacy: both vaults receive the whole tax, 200000 * 10% = 20000.
		if a, n := d.guildZones[armia].TaxVault, d.guildZones[noatum].TaxVault; a != 20_000 || n != 20_000 {
			t.Errorf("vaults armia %d noatum %d, want 20000 20000", a, n)
		}
	})
}

// A player of the kingdom that owns Noatum teleports free (_MSG_ReqTeleport.cpp:31).
func TestPaidTeleportFreeForNoatumKingdom(t *testing.T) {
	d, w, _ := startCityTax(t)
	runInLoop(t, w, func() {
		s, e := w.SessionByName("Hero")
		d.guildZones[noatum].Clan = 7
		e.Clan = 7
		w.SetEntityPos(e.ID, 2457, 2017) // Erion to Noatum, 700 gold
		e.Coin = 1000
		d.reqTeleport(w, s, protocol.Header{}, nil)
		if e.Coin != 1000 || d.guildZones[noatum].TaxVault != 0 {
			t.Errorf("coin %d vault %d, want 1000 0 (free)", e.Coin, d.guildZones[noatum].TaxVault)
		}
	})
}
