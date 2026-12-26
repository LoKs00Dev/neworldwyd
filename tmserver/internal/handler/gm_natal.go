package handler

import (
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/worldevents"
)

// gmNatal liga (on) ou desliga o modo Natal: neve fixa para todos.
// +set natal <0|1> é pedido do usuário, não existe no legado. O estado vive até
// reiniciar o servidor, como +set rate.
func (d *Dispatcher) gmNatal(w *world.World, s *world.Session, on bool) {
	if on == d.natalOn {
		msg := "Natal j\xe1 est\xe1 desligado (+set natal 1 liga)."
		if on {
			msg = "Natal j\xe1 est\xe1 ativo (+set natal 0 desliga)."
		}
		d.sendClientMessage(w, s, msg)
		return
	}
	d.natalOn = on
	weather, notice := int32(worldevents.WeatherTwo), "Feliz Natal! O evento de Natal come\xe7ou."
	d.events.forceWeather = weather
	if !on {
		weather, notice = worldevents.WeatherClear, "O evento de Natal terminou."
		d.events.forceWeather = weatherAuto
	}
	if d.events.weather != weather {
		d.setWeather(w, weather)
	}
	d.log.Info("gm natal", "account", s.AccountName, "on", on)
	d.noticeAll(w, notice)
}
