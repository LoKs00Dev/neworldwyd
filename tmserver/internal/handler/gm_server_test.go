package handler

import (
	"bytes"
	"testing"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestGMAttMapAndEvent covers +attmap (imple.cpp:1130) and +event (imple.cpp:1587).
func TestGMAttMapAndEvent(t *testing.T) {
	addr, d, w, _ := startKefraServer(t, gmDB())
	c := enterWorldAs(t, addr, "mod")
	defer c.Close()
	runInLoop(t, w, func() {
		attrs := &content.Grid{Dim: content.AttributeMapDim, Data: make([]byte, content.AttributeMapDim*content.AttributeMapDim)}
		attrs.Data[(5/4)*attrs.Dim+5/4] = 65 // the mod stands at 5,5
		d.attrs = attrs
	})

	gmFrame(t, c, "+attmap")
	if pl := expect(t, c, protocol.MsgMessagePanel); !bytes.Contains(pl, []byte("Atributo do mapa \xe9 65")) {
		t.Errorf("attmap panel %q", pl)
	}
	gmFrame(t, c, "+event")
	if pl := expect(t, c, protocol.MsgMessagePanel); !bytes.Contains(pl, []byte("rate:1/")) {
		t.Errorf("event panel %q", pl)
	}
}

// TestGMReload covers +reloadnpc, +reloadguild, +readguildname and +trn.
func TestGMReload(t *testing.T) {
	d, w, s, e := startOnePlayer(t)
	done := make(chan struct{})
	runInLoop(t, w, func() {
		w.RegisterGenerators([]*world.Generator{{MinuteGenerate: 1, CurrentNumMob: 2}})
		d.SetGeneratorLoader(func() []*world.Generator {
			defer close(done)
			return []*world.Generator{{MinuteGenerate: 9}}
		})
		d.runLegacyGM(w, s, "reloadnpc")
		for _, line := range []string{"reloadguild", "readguildname"} {
			d.guildStateBusy, d.guildStateLoad = false, true
			d.runLegacyGM(w, s, line)
			if d.guildStateLoad && !d.guildStateBusy {
				t.Errorf("%s did not reload the guild state", line)
			}
		}
		x, y := e.X, e.Y
		if !d.runLegacyGM(w, s, "trn") || e.X != x || e.Y != y {
			t.Errorf("trn moved the GM to %d,%d", e.X, e.Y)
		}
	})
	<-done
	deadline := time.Now().Add(2 * time.Second)
	for reloaded := false; !reloaded; {
		runInLoop(t, w, func() {
			g := w.GeneratorAt(0)
			reloaded = g.MinuteGenerate == 9 && g.CurrentNumMob == 2
		})
		if time.Now().After(deadline) {
			t.Fatal("generators not reloaded")
		}
	}
}
