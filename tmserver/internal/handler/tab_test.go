package handler

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
)

func TestCommandTab(t *testing.T) {
	tests := []struct {
		name        string
		level       int
		classMaster uint8
		wantTab     string
		wantRefuse  bool
	}{
		{name: "mortal 69 sets", level: 69, classMaster: classMasterMortal, wantTab: "Mestre"},
		{name: "mortal 68 refused", level: 68, classMaster: classMasterMortal, wantRefuse: true},
		{name: "arch low level sets", level: 1, classMaster: classMasterArch, wantTab: "Mestre"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := chatDB()
			st := db.loads[7]
			st.Level, st.ClassMaster = tt.level, tt.classMaster
			db.loads[7] = st
			addr, stop, _ := startServerClock(t, db)
			defer stop()
			a := enterWorldAs(t, addr, "tester")
			defer a.Close()
			drainRaw(t, a)

			whisperFrame(t, a, "tab", "Mestre")
			if tt.wantRefuse {
				want := fmt.Sprintf(dnLevelLimitFm, tabLimitLevel)
				if panel := expect(t, a, protocol.MsgMessagePanel); !bytes.Contains(panel, []byte(want)) {
					t.Errorf("panel = %q, want %q", panel, want)
				}
				return
			}
			var mob []byte
			for mob == nil {
				ty, p, ok := readMaybeRaw(t, a)
				if !ok {
					t.Fatal("no CreateMob after /tab")
				}
				if ty == protocol.MsgCreateMob {
					mob = p
				}
			}
			if got := cstr(mob[190:216]); got != tt.wantTab {
				t.Errorf("CreateMob.Tab = %q, want %q", got, tt.wantTab)
			}
		})
	}
}

func TestCreateMobTabTruncated(t *testing.T) {
	body := protocol.EncodeCreateMobBody(protocol.CreateMobData{Tab: "0123456789012345678901234567890"})
	if got := cstr(body[190:216]); got != "0123456789012345678901234" {
		t.Errorf("Tab = %q, want 25 bytes + NUL", got)
	}
}
