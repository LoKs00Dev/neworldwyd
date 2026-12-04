package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestGuildZoneGuard(t *testing.T) {
	d, w, s, e := startOnePlayer(t)
	attrs := &content.Grid{Dim: content.AttributeMapDim, Data: make([]byte, content.AttributeMapDim*content.AttributeMapDim)}
	attrs.Data[(1700/4)*attrs.Dim+2500/4] = guildZoneAttr // inside Azran
	attrs.Data[(100/4)*attrs.Dim+100/4] = guildZoneAttr   // outside every city
	for _, tc := range []struct {
		name         string
		owner, guild uint16
		level        int32
		x, y         int16
		wantBlocked  bool
	}{
		{"other guild", 5, 6, 100, 2500, 1700, true},
		{"owner", 5, 5, 100, 2500, 1700, false},
		{"unowned city, guildless", 0, 0, 100, 2500, 1700, false},
		{"unowned city, guilded", 0, 6, 100, 2500, 1700, true},
		{"GM", 5, 0, 1000, 2500, 1700, false},
		{"outside cities", 5, 6, 100, 100, 100, false},
		{"unmarked cell", 5, 6, 100, 2520, 1700, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runInLoop(t, w, func() {
				d.attrs = attrs
				d.guildZones[world.Village(2500, 1700)].ChargeGuild = tc.owner
				e.Guild, e.Level = tc.guild, tc.level
				panels := w.SentOfType(s, protocol.MsgMessagePanel)
				if got := d.guildZoneGuard(w, s, e, tc.x, tc.y); got != tc.wantBlocked {
					t.Fatalf("blocked = %v, want %v", got, tc.wantBlocked)
				}
				if got := w.SentOfType(s, protocol.MsgMessagePanel) > panels; got != tc.wantBlocked {
					t.Errorf("refusal panel sent = %v", got)
				}
			})
		})
	}
}
