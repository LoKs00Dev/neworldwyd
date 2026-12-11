package handler

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestCommandSndShownByNick(t *testing.T) {
	addr, stop, _ := startServerClock(t, chatDB())
	defer stop()
	a := enterWorldAs(t, addr, "tester")
	defer a.Close()
	b := enterWorldAs(t, addr, "tradeb") // name "HeroB"
	defer b.Close()
	drainRaw(t, b)

	whisperFrame(t, b, "snd", "volto ja")
	if p := expect(t, b, protocol.MsgMessagePanel); !bytes.Contains(p, []byte(nnSndMessage+" volto ja")) {
		t.Fatalf("/snd echo = %q", p)
	}
	drainRaw(t, a)
	whisperFrame(t, a, "nick", "HeroB")
	expect(t, a, protocol.MsgMessageChat)
	if p := expect(t, a, protocol.MsgMessagePanel); !bytes.Contains(p, []byte(nnSndMessage+" volto ja")) {
		t.Errorf("/nick away line = %q", p)
	}
}

func TestCommandGuildList(t *testing.T) {
	db := chatDB()
	for _, id := range []int64{7, 11} {
		st := db.loads[id]
		st.GuildID = 5
		db.loads[id] = st
	}
	addr, d, w, _ := startKefraServer(t, db)
	a := enterWorldAs(t, addr, "tester")
	defer a.Close()
	b := enterWorldAs(t, addr, "tradeb")
	defer b.Close()
	runInLoop(t, w, func() {
		d.guildWars[5], d.guildWars[9] = 9, 5 // mutual war
		d.guildAllies[3] = 5                  // guild 3 recognizes us
		w.SetGuildName(9, "Rivais")
	})
	drainRaw(t, a)

	whisperFrame(t, a, "guild", "")
	want := []string{"Hero HeroB ", fmt.Sprintf(snYouAreAtWar, "Rivais"), fmt.Sprintf(snAllyFromS, "3")}
	for _, txt := range want {
		if p := expect(t, a, protocol.MsgMessagePanel); !bytes.Contains(p, []byte(txt)) {
			t.Errorf("panel = %q, want %q", p, txt)
		}
	}
}

func TestCommandEndGuildRelation(t *testing.T) {
	db := chatDB()
	st := db.loads[7]
	st.GuildID, st.GuildLevel = 5, guildLeaderLevel
	st.Equip[capeEquipSlot] = world.Item{Index: 543}
	db.loads[7] = st
	addr, d, w, _ := startKefraServer(t, db)
	a := enterWorldAs(t, addr, "tester")
	defer a.Close()
	drainRaw(t, a)

	whisperFrame(t, a, "fimguerra", "")
	if p := expect(t, a, protocol.MsgMessagePanel); !bytes.Contains(p, []byte(nnOnlyNamedGuild)) {
		t.Fatalf("unnamed guild panel = %q", p)
	}

	runInLoop(t, w, func() {
		d.guildWars[5], d.guildAllies[5] = 9, 3
		w.SetGuildName(5, "Nossa")
	})
	whisperFrame(t, a, "fimguerra", "")
	// One-sided declaration: only the guild notice, no war info (Server.cpp:8622-8630).
	if got, want := readPanelText(t, a), fmt.Sprintf(ssWarDeclareCancel, "Nossa", ""); got != want {
		t.Fatalf("end panel = %q, want %q", got, want)
	}
	whisperFrame(t, a, "fimirma", "")
	expect(t, a, protocol.MsgSendWarInfo)
	runInLoop(t, w, func() {
		if _, ok := d.guildWars[5]; ok {
			t.Error("war not cleared")
		}
		if _, ok := d.guildAllies[5]; ok {
			t.Error("ally not cleared")
		}
	})
}
