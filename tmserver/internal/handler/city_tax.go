package handler

import "github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"

// City tax (_MSG_Buy.cpp:104-273, _MSG_Sell.cpp:178-215, _MSG_ReqBuy.cpp:160-180,
// _MSG_ReqTeleport.cpp:44-50). The legacy accrues it in the Exp of each city's
// collector NPC (MOB.Merchant 6); here it is GuildZone.TaxVault, so it also
// accrues while that NPC is absent or still wears the previous owner's tag.
const (
	defaultCityTax = 5 // g_pGuildZone static init and the shipped Guild.txt
	// cityTaxVaultCap stops accrual. The legacy uses 2e11 on most paths.
	cityTaxVaultCap = 200_000_000_000
	// npcTaxCollector is the collector's MOB.Merchant tag (Server.cpp:3641).
	npcTaxCollector = 6
)

// cityTax is the percent tax of a village, 0 outside the cities.
func (d *Dispatcher) cityTax(village int) int16 {
	if village < 0 || village >= len(d.guildZones) {
		return 0
	}
	return int16(d.guildZones[village].CityTax)
}

func (d *Dispatcher) creditCityTax(village int, amount int64) {
	// Zones that are not loaded yet would be overwritten by the load.
	if !d.guildStateLoad || amount <= 0 || village < 0 || village >= len(d.guildZones) {
		return
	}
	z := &d.guildZones[village]
	if z.TaxVault >= cityTaxVaultCap {
		return
	}
	z.TaxVault += amount
	d.taxDirty = true
}

// shopPrice applies the village tax and the owner guild's 30% discount to an NPC
// price. guildShare is the tax half the vaults split, computed before discount.
func (d *Dispatcher) shopPrice(base int32, village int, guild uint16) (price, guildShare int64) {
	price = int64(base)
	if tax := int64(d.cityTax(village)); tax > 0 && tax < 30 {
		price += price * tax / 100
		guildShare = (price - int64(base)) / 2
	}
	if guild != 0 && village >= 0 && village < len(d.guildZones) && d.guildZones[village].ChargeGuild == guild {
		price = 7 * price / 10
	}
	return price, guildShare
}

// tickCityTaxSave persists the vaults once a minute instead of on every trade.
// shortcut: up to a minute of tax is lost on shutdown; flush on shutdown if it matters.
func (d *Dispatcher) tickCityTaxSave(w *world.World) {
	if !d.taxDirty || d.tickCount%weatherTickPeriod != 0 {
		return
	}
	d.taxDirty = false
	d.saveGuildZones(w)
}
