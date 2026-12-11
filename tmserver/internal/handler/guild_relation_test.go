package handler

import (
	"fmt"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestGuildRelationStates ports DoWar/DoAlly (Server.cpp:8542-8690): a war is
// declared, then started when the other side declares back; a new target is
// refused while at war; ending a mutual war clears both sides; any ally request
// while allied ends the alliance. Each step tells the players.
func TestGuildRelationStates(t *testing.T) {
	db := chatDB()
	st := db.loads[7]
	st.GuildID, st.GuildLevel = 5, guildLeaderLevel
	st.Equip[capeEquipSlot] = world.Item{Index: 543}
	db.loads[7] = st
	addr, d, w, _ := startKefraServer(t, db)
	a := enterWorldAs(t, addr, "tester")
	defer a.Close()
	drainRaw(t, a)
	runInLoop(t, w, func() {
		w.SetGuildName(5, "Nossa")
		w.SetGuildName(9, "Rival")
		w.SetGuildName(3, "Amiga")
	})
	state := func(fn func()) { runInLoop(t, w, fn) }

	send(t, a, protocol.MsgWar, protocol.EncodeStandardParm2(5, 9))
	if got, want := readPanelText(t, a), fmt.Sprintf(ssWarDeclared, "Nossa", "Rival"); got != want {
		t.Fatalf("declare panel = %q, want %q", got, want)
	}
	state(func() {
		// Called in the loop: a refusal sends nothing to wait on.
		s, _ := w.SessionByName("Hero")
		d.war(w, s, protocol.Header{}, protocol.EncodeStandardParm2(5, 3))
		if d.guildWars[5] != 9 {
			t.Errorf("new target while at war: war = %d, want 9", d.guildWars[5])
		}
		d.guildWars[5] = 0
		d.guildWars[9] = 5 // Rival already declared on us
	})
	send(t, a, protocol.MsgWar, protocol.EncodeStandardParm2(5, 9))
	if got, want := readPanelText(t, a), fmt.Sprintf(ssWarStarted, "Nossa", "Rival"); got != want {
		t.Fatalf("start panel = %q, want %q", got, want)
	}
	whisperFrame(t, a, "fimguerra", "")
	if got, want := readPanelText(t, a), fmt.Sprintf(ssWarCanceled, "Nossa", "Rival"); got != want {
		t.Fatalf("end panel = %q, want %q", got, want)
	}
	state(func() {
		if d.guildWars[5] != 0 || d.guildWars[9] != 0 {
			t.Errorf("mutual war not cleared on both sides: %d/%d", d.guildWars[5], d.guildWars[9])
		}
		d.guildAllies[5] = 3
	})
	send(t, a, protocol.MsgGuildAlly, protocol.EncodeStandardParm2(5, 9))
	if got, want := readPanelText(t, a), fmt.Sprintf(ssAllyCanceled, "Nossa", "Amiga"); got != want {
		t.Fatalf("ally panel = %q, want %q", got, want)
	}
	state(func() {
		if _, ok := d.guildAllies[5]; ok {
			t.Error("an ally request while allied must end the alliance")
		}
	})
}
