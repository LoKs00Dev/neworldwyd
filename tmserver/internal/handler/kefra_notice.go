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

// legacyCitizenDropBonus is the global Citizen (Server.cpp:649). Nothing else
// reads it: the login line below is the only thing it ever did.
const legacyCitizenDropBonus = 80

const dnTownspeopleFmt = "Por ser cidad\xe3o deste servidor voc\xea ganhou %d B\xf4nus Drop." // _DN_TOWNSPEOPLE (423)

// sendLoginNotices sends the enter-world panels in the legacy order
// (ProcessDBMessage.cpp:1178-1212): the Kefra defeat notice while Kefra stays
// defeated, then the townspeople line every login. The kingdom-war bonus and
// guild notice between them are never set in the legacy (g_pRvrWar.Bonus,
// g_quests.MsgGuild), so they are not ported.
func (d *Dispatcher) sendLoginNotices(w *world.World, s *world.Session) {
	if st, loaded := w.KefraState(); loaded && st.Defeated && st.DefeatNotice != "" {
		d.sendClientMessage(w, s, st.DefeatNotice)
	}
	d.sendClientMessage(w, s, fmt.Sprintf(dnTownspeopleFmt, legacyCitizenDropBonus))
}
