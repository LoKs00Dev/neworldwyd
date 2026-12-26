package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/worldevents"
)

func TestGMNatalOnOff(t *testing.T) {
	d, w, s, _ := startOnePlayer(t)
	runInLoop(t, w, func() {
		weatherSent := func() int { return int(w.SentOfType(s, protocol.MsgUpdateWeather)) }

		d.runLegacyGM(w, s, "set natal 1")
		if d.events.weather != worldevents.WeatherTwo || d.events.forceWeather != worldevents.WeatherTwo {
			t.Fatalf("weather = %d force %d, want snow pinned", d.events.weather, d.events.forceWeather)
		}

		// a neve é reenviada a cada passada, mesmo sem mudar de valor
		before := weatherSent()
		d.tickCount = weatherTickPeriod
		d.tickWeather(w)
		if got := weatherSent() - before; got != 1 {
			t.Fatalf("weather packets on tick = %d, want 1", got)
		}

		d.runLegacyGM(w, s, "set natal 0")
		if d.events.weather != worldevents.WeatherClear || d.events.forceWeather != weatherAuto || d.natalOn {
			t.Fatalf("weather = %d force %d on %v, want clear + auto + off", d.events.weather, d.events.forceWeather, d.natalOn)
		}
	})
}
