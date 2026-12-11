package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// The patrol NPCs walk their route and say the segment line when they leave it
// (ProcessSecMinTimer.cpp:1945-1955); shopkeepers stay put (user's choice).
func TestPatrolNPCWalksAndSpeaks(t *testing.T) {
	d, w, s, e := startOnePlayer(t)
	runInLoop(t, w, func() {
		w.RegisterGenerators([]*world.Generator{{SegmentAction: [4]string{"ola"}}})
		spawn := func(name string, y int16) *world.Entity {
			x := e.X + 1
			return w.Entity(w.SpawnMobAt(world.MobSpawn{
				Template: npcTemplate(t, name), X: x, Y: y, GenIndex: 0, RouteType: 2,
				SegX: [5]int16{x, 0, 0, 0, x + 3}, SegY: [5]int16{y, 0, 0, 0, y},
			}))
		}
		guard, shop := spawn("Jardineiro", e.Y+1), spawn("Arnold", e.Y+2)
		gx, sx := guard.X, shop.X
		said := w.SentOfType(s, protocol.MsgMessageChat)
		d.Tick(w)
		d.Tick(w)
		if guard.X <= gx {
			t.Errorf("patrol NPC did not walk: x=%d", guard.X)
		}
		if shop.X != sx {
			t.Errorf("shopkeeper walked: x=%d, want %d", shop.X, sx)
		}
		if got := w.SentOfType(s, protocol.MsgMessageChat) - said; got != 1 {
			t.Errorf("chat lines = %d, want 1", got)
		}
		w.DespawnMob(guard.ID, 0)
		w.DespawnMob(shop.ID, 0)
	})
}
