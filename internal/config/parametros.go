package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode"

	"compensa/internal/model"
	"compensa/internal/normalize"
)

type ReglaTrans struct {
	TiposMovimiento    []int    `json:"tipos_movimiento"`
	CodigosTransaccion []string `json:"codigos_transaccion"`
}

type Parametros struct {
	Cuentas struct {
		Compensacion string `json:"compensacion"`
		Rechazos     string `json:"rechazos"`
	} `json:"cuentas"`
	ReglasTrans struct {
		Compensacion ReglaTrans `json:"compensacion"`
		Rechazos     ReglaTrans `json:"rechazos"`
	} `json:"reglas_trans"`
	Liquidacion     LiquidacionConfig `json:"liquidacion"`
	ToleranciaMonto float64           `json:"tolerancia_monto"`
}

func DefaultParametros() *Parametros {
	p := &Parametros{}
	p.Cuentas.Compensacion = defaultCuentaCompensacion
	p.Cuentas.Rechazos = defaultCuentaRechazos
	p.ReglasTrans.Compensacion = ReglaTrans{
		TiposMovimiento:    []int{0},
		CodigosTransaccion: []string{},
	}
	p.ReglasTrans.Rechazos = ReglaTrans{
		TiposMovimiento:    []int{5},
		CodigosTransaccion: []string{"CR"},
	}
	p.Liquidacion = defaultLiquidacion()
	p.ToleranciaMonto = defaultToleranciaMonto
	return p
}

func LoadParametros(path string) (*Parametros, error) {
	if path == "" {
		path = "./parametros.json"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			p := DefaultParametros()
			if saveErr := SaveParametros(path, p); saveErr != nil {
				return p, nil
			}
			return p, nil
		}
		return nil, fmt.Errorf("read parametros: %w", err)
	}
	var p Parametros
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("parse parametros: %w", err)
	}
	applyParametrosDefaults(&p)
	return &p, nil
}

func applyParametrosDefaults(p *Parametros) {
	if p.Cuentas.Compensacion == "" {
		p.Cuentas.Compensacion = defaultCuentaCompensacion
	}
	if p.Cuentas.Rechazos == "" {
		p.Cuentas.Rechazos = defaultCuentaRechazos
	}
	if len(p.ReglasTrans.Compensacion.TiposMovimiento) == 0 {
		p.ReglasTrans.Compensacion.TiposMovimiento = []int{0}
	}
	if len(p.ReglasTrans.Rechazos.TiposMovimiento) == 0 {
		p.ReglasTrans.Rechazos.TiposMovimiento = []int{5}
	}
	if p.ReglasTrans.Rechazos.CodigosTransaccion == nil {
		p.ReglasTrans.Rechazos.CodigosTransaccion = []string{"CR"}
	}
	if p.ReglasTrans.Compensacion.CodigosTransaccion == nil {
		p.ReglasTrans.Compensacion.CodigosTransaccion = []string{}
	}
	if p.ToleranciaMonto == 0 {
		p.ToleranciaMonto = defaultToleranciaMonto
	}
	if p.Liquidacion.DiasHabilesPostEfectivo == 0 {
		p.Liquidacion.DiasHabilesPostEfectivo = 1
	}
	if p.Liquidacion.Agencias == nil {
		p.Liquidacion.Agencias = map[string]ReglaLiquidacionAgencia{}
	}
}

func SaveParametros(path string, p *Parametros) error {
	if path == "" {
		path = "./parametros.json"
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func (p *Parametros) Validate() error {
	if !isAccountDigits(p.Cuentas.Compensacion) {
		return fmt.Errorf("cuenta compensacion invalida")
	}
	if !isAccountDigits(p.Cuentas.Rechazos) {
		return fmt.Errorf("cuenta rechazos invalida")
	}
	if len(p.ReglasTrans.Compensacion.TiposMovimiento) == 0 {
		return fmt.Errorf("compensacion requiere al menos un tipo de movimiento")
	}
	if len(p.ReglasTrans.Rechazos.TiposMovimiento) == 0 {
		return fmt.Errorf("rechazos requiere al menos un tipo de movimiento")
	}
	for _, c := range p.ReglasTrans.Compensacion.CodigosTransaccion {
		if c != strings.ToUpper(strings.TrimSpace(c)) || strings.Contains(c, " ") {
			return fmt.Errorf("codigo transaccion compensacion invalido: %q", c)
		}
	}
	for _, c := range p.ReglasTrans.Rechazos.CodigosTransaccion {
		if c != strings.ToUpper(strings.TrimSpace(c)) || strings.Contains(c, " ") {
			return fmt.Errorf("codigo transaccion rechazos invalido: %q", c)
		}
	}
	if p.ToleranciaMonto <= 0 {
		return fmt.Errorf("tolerancia_monto debe ser positiva")
	}
	return nil
}

func (p *Parametros) Normalize() {
	p.Cuentas.Compensacion = normalize.Account(p.Cuentas.Compensacion)
	p.Cuentas.Rechazos = normalize.Account(p.Cuentas.Rechazos)
	normalizeCodigos(&p.ReglasTrans.Compensacion.CodigosTransaccion)
	normalizeCodigos(&p.ReglasTrans.Rechazos.CodigosTransaccion)
}

func normalizeCodigos(codes *[]string) {
	var out []string
	for _, c := range *codes {
		c = strings.ToUpper(strings.TrimSpace(c))
		if c != "" {
			out = append(out, c)
		}
	}
	*codes = out
}

func isAccountDigits(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func LoadWithParametros(configPath string) (*Config, error) {
	cfg, err := Load(configPath)
	if err != nil {
		return nil, err
	}
	paramPath := cfg.ParametrosPath
	if paramPath == "" {
		paramPath = "./parametros.json"
	}
	if err := InitGlobal(paramPath); err != nil {
		return nil, err
	}
	return cfg, nil
}

func MatchesRegla(t model.TransRecord, cuenta string, regla ReglaTrans) bool {
	if !normalize.AccountsMatchContable(cuenta, t.CuentaContable) {
		return false
	}
	if !containsInt(regla.TiposMovimiento, t.TipoMov) {
		return false
	}
	if len(regla.CodigosTransaccion) == 0 {
		return true
	}
	cod := strings.ToUpper(strings.TrimSpace(t.CodTrans))
	for _, c := range regla.CodigosTransaccion {
		if cod == c {
			return true
		}
	}
	return false
}

func FilterTransByRegla(trans []model.TransRecord, cuenta string, regla ReglaTrans) []model.TransRecord {
	var out []model.TransRecord
	for _, t := range trans {
		if MatchesRegla(t, cuenta, regla) {
			out = append(out, t)
		}
	}
	return out
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
