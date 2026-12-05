package handler

import (
	"fmt"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

const kefraGuildFame = 100

// announceKefraDefeat is the KEFRA_BOSS death notice (MobKilled.cpp, region
// Kefra): the killer's guild gains fame and is named. Without a guild the nick is
// named instead, where the legacy printed "CdK". It returns the notice sent
// ("" when no player gets the credit), which is saved for later logins.
func (d *Dispatcher) announceKefraDefeat(w *world.World, killer *world.Entity) string {
	if killer != nil && !world.IsPlayer(killer.ID) {
		killer = w.Entity(killer.Summoner) // a pet's kill belongs to its owner
	}
	if killer == nil || !world.IsPlayer(killer.ID) {
		return ""
	}
	var notice string
	if killer.Guild == 0 {
		notice = fmt.Sprintf("%s derrotou Kefra!.", killer.Name)
	} else {
		if gi, ok := w.GuildInfo(killer.Guild); ok {
			d.setGuildFame(w, killer.Guild, gi.Fame+kefraGuildFame)
		}
		notice = fmt.Sprintf("A guilda %s derrotou Kefra!.", d.guildDisplayName(w, killer.Guild))
	}
	d.noticeAll(w, notice)
	return notice
}

// sendKefraNotice repeats the defeat notice to a character entering the world
// while Kefra stays defeated (ProcessDBMessage.cpp:1179).
func (d *Dispatcher) sendKefraNotice(w *world.World, s *world.Session) {
	if st, loaded := w.KefraState(); loaded && st.Defeated && st.DefeatNotice != "" {
		d.sendClientMessage(w, s, st.DefeatNotice)
	}
}
