package handler

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
)

func TestInfoCommands(t *testing.T) {
	tests := []struct {
		name     string
		cmd      string
		stage    uint8
		citizen  uint8
		wantText string
		wantRe   string
	}{
		{name: "qst none", cmd: "qst", wantText: nnNoHaveQuest},
		{name: "qst stage 3", cmd: "qst", stage: 3, wantText: fmt.Sprintf(dnPlayQuestFmt, "Contrato de Thelion")},
		{name: "getout", cmd: "getout", citizen: 2, wantText: dnNoTownspeople},
		{name: "time", cmd: "time", wantRe: `^\d{2}-\d{2}-\d{4} \d{2}:\d{2}:\d{2}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := chatDB()
			st := db.loads[7]
			st.ArchCrystalStage, st.Citizen = tt.stage, tt.citizen
			db.loads[7] = st
			addr, stop, _ := startServerClock(t, db)
			defer stop()
			a := enterWorldAs(t, addr, "tester")
			defer a.Close()
			drainRaw(t, a)

			whisperFrame(t, a, tt.cmd, "")
			panel := expect(t, a, protocol.MsgMessagePanel)
			if tt.wantRe != "" && !regexp.MustCompile(tt.wantRe).Match(panel) || !bytes.Contains(panel, []byte(tt.wantText)) {
				t.Errorf("/%s panel = %q, want %q", tt.cmd, panel, tt.wantText)
			}
			if tt.cmd != "getout" {
				return
			}
			send(t, a, protocol.MsgCharacterLogout, nil)
			expect(t, a, protocol.MsgCNFCharacterLogout)
			if save, n := db.lastSavedChar(); n == 0 || save.Citizen != 0 {
				t.Errorf("logout save citizen = %d (saves %d), want 0", save.Citizen, n)
			}
		})
	}
}

type balanceDB struct {
	*fakeDB
	bal int32
}

func (db *balanceDB) DonateBalance(context.Context, int64) (int32, error) { return db.bal, nil }

func TestCommandDonate(t *testing.T) {
	addr, stop, _ := startServerClock(t, &balanceDB{fakeDB: chatDB(), bal: 1200})
	defer stop()
	a := enterWorldAs(t, addr, "tester")
	defer a.Close()
	drainRaw(t, a)

	whisperFrame(t, a, "donate", "")
	want := fmt.Sprintf(donateBalanceFmt, 1200)
	if p := expect(t, a, protocol.MsgMessagePanel); !bytes.Contains(p, []byte(want)) {
		t.Errorf("/donate panel = %q, want %q", p, want)
	}
}
