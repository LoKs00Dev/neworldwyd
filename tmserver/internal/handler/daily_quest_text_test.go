package handler

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// The quest text goes to the EXP panel with the legacy colours
// (ProcessDBMessage.cpp:1084-1097, MobKilled.cpp:2605-2609); sent as chat, the
// client printed garbage in the middle of the lines.
func TestDailyQuestText(t *testing.T) {
	type line struct {
		text  string
		color uint32
	}
	const (
		greenYellow = 0xFFADFF2F
		golden      = 0xFFFEAA00
		white       = 0xFFFFFFFF
		yellow      = 0xFFFFFF00
	)
	for _, tt := range []struct {
		name   string
		reward uint8
		kill   bool
		want   []line
	}{
		{name: "login", reward: 5, want: []line{
			{"Quest Diaria:", greenYellow}, {"Mate os monstros:", golden}, {"A(2), B(1) e C(1).", white},
			{"Receba:", golden}, {"Poeira (qnt. 5)", white}, {"1000 de EXP & 500 de Gold.", white},
		}},
		{name: "login, reward without quantity", want: []line{
			{"Quest Diaria:", greenYellow}, {"Mate os monstros:", golden}, {"A(2), B(1) e C(1).", white},
			{"Receba:", golden}, {"Poeira", white}, {"1000 de EXP & 500 de Gold.", white},
		}},
		{name: "completion", reward: 5, kill: true, want: []line{
			{"Adquiriu 1000 de exp", expPanelDefaultColor}, {"Adquiriu 500 de gold", yellow},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			addr, d, w, _ := startKefraServer(t, perzenDB(0))
			c := enterWorld(t, addr)
			defer c.Close()
			drainRaw(t, c)
			runInLoop(t, w, func() {
				s, e := w.SessionByName("Hero")
				d.dailyQuests = testQuests()
				def := d.dailyQuests[1]
				def.Effects[0][1] = tt.reward
				d.dailyQuests[1] = def
				d.itemNames = map[int]string{202: "A", 203: "B", 204: "C", 419: "Poeira"}
				now := time.Now()
				s.DailyQuest = &world.DailyQuest{Index: 1, LastTime: now.Unix()} // no redraw
				if tt.kill {
					s.DailyQuest.Counts = [3]int16{2, 1, 0}
					d.dailyQuestKill(w, s, e, faceMob(204))
					return
				}
				d.dailyQuestLogin(w, s, now)
			})
			var got []line
			for {
				ty, body, ok := readMaybe(t, c)
				if !ok {
					break
				}
				if ty == protocol.MsgMessageChat {
					t.Errorf("quest text sent as chat: %q", body)
				}
				if ty == protocol.MsgExpPanel {
					text, _, _ := bytes.Cut(body[:protocol.MessageLength], []byte{0})
					l := line{string(text), binary.LittleEndian.Uint32(body[protocol.MessageLength:])}
					if l.text[0] != '+' { // the kill EXP line is not quest text
						got = append(got, l)
					}
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("panel = %v, want %v", got, tt.want)
			}
		})
	}
}
