package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

const kefraGuildFame = 100

// announceKefraDefeat is the KEFRA_BOSS death notice (MobKilled.cpp, region
// Kefra): the killer's guild gains fame and is named. Without a guild the nick is
// named instead, where the legacy printed "CdK".
func (d *Dispatcher) announceKefraDefeat(w *world.World, killer *world.Entity) {
	if killer != nil && !world.IsPlayer(killer.ID) {
		killer = w.Entity(killer.Summoner) // a pet's kill belongs to its owner
	}
	if killer == nil || !world.IsPlayer(killer.ID) {
		return
	}
	if killer.Guild == 0 {
		d.noticeAll(w, fmt.Sprintf("%s derrotou Kefra!.", killer.Name))
		return
	}
	if gi, ok := w.GuildInfo(killer.Guild); ok {
		d.setGuildFame(w, killer.Guild, gi.Fame+kefraGuildFame)
	}
	d.noticeAll(w, fmt.Sprintf("A guilda %s derrotou Kefra!.", d.guildDisplayName(w, killer.Guild)))
}
