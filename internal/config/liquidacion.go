package config

import (
	"strconv"
	"time"
)

type ReglaLiquidacionAgencia struct {
	DiasHabilesPostEfectivo int    `json:"dias_habiles_post_efectivo"`
	Nota                    string `json:"nota,omitempty"`
}

type LiquidacionConfig struct {
	DiasHabilesPostEfectivo int                              `json:"dias_habiles_post_efectivo"`
	Agencias                map[string]ReglaLiquidacionAgencia `json:"agencias"`
}

func defaultLiquidacion() LiquidacionConfig {
	return LiquidacionConfig{
		DiasHabilesPostEfectivo: 1,
		Agencias:                map[string]ReglaLiquidacionAgencia{},
	}
}

func (p *Parametros) liquidacion() LiquidacionConfig {
	if p.Liquidacion.DiasHabilesPostEfectivo == 0 && len(p.Liquidacion.Agencias) == 0 {
		return defaultLiquidacion()
	}
	if p.Liquidacion.DiasHabilesPostEfectivo == 0 {
		p.Liquidacion.DiasHabilesPostEfectivo = 1
	}
	if p.Liquidacion.Agencias == nil {
		p.Liquidacion.Agencias = map[string]ReglaLiquidacionAgencia{}
	}
	return p.Liquidacion
}

func Liquidacion() LiquidacionConfig {
	return Global().liquidacion()
}

func DiasHabilesLiquidacion(agencia int) int {
	cfg := Liquidacion()
	days := cfg.DiasHabilesPostEfectivo
	if days <= 0 {
		days = 1
	}
	key := strconv.Itoa(agencia)
	if rule, ok := cfg.Agencias[key]; ok && rule.DiasHabilesPostEfectivo > 0 {
		days = rule.DiasHabilesPostEfectivo
	}
	return days
}

func ExpectedLiquidacionDate(fechaEfectivo time.Time, agencia int) time.Time {
	return AddBusinessDays(truncateDate(fechaEfectivo), DiasHabilesLiquidacion(agencia))
}

// LiquidacionVencida indica si al cierre ya debio existir respuesta SICOM.
func LiquidacionVencida(fechaEfectivo, fechaCierre time.Time, agencia int) bool {
	expected := ExpectedLiquidacionDate(fechaEfectivo, agencia)
	return !truncateDate(fechaCierre).Before(expected)
}

func AddBusinessDays(t time.Time, days int) time.Time {
	if days <= 0 {
		return truncateDate(t)
	}
	cur := truncateDate(t)
	for added := 0; added < days; {
		cur = cur.AddDate(0, 0, 1)
		if isBusinessDay(cur) {
			added++
		}
	}
	return cur
}

func isBusinessDay(t time.Time) bool {
	wd := t.Weekday()
	return wd != time.Saturday && wd != time.Sunday
}

func truncateDate(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// FechasLiquidacionBusqueda devuelve fechas efectivas SICOM a probar al matchear un cheque.
func FechasLiquidacionBusqueda(fechaEfectivo time.Time, agencia int) []time.Time {
	start := truncateDate(fechaEfectivo)
	end := ExpectedLiquidacionDate(fechaEfectivo, agencia)
	var out []time.Time
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		out = append(out, d)
	}
	return out
}
