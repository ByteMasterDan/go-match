package ui

import (
	"encoding/json"
	"net/http"

	"compensa/internal/config"
)

var parametrosHelp = map[string]string{
	"cuentas.compensacion":              "TRAGLN - cuenta contable real de ingreso de cheques (conservar digitos completos; CSV puede mostrar variante redondeada por Excel)",
	"cuentas.rechazos":                  "TRAGLN - cuenta contable de abonos por rechazo de compensacion",
	"reglas_trans.compensacion.tipos_movimiento":    "TRADCC - tipos de movimiento para cargos (ej. 0=cargos)",
	"reglas_trans.compensacion.codigos_transaccion": "TRACDE - codigos permitidos (vacio = todos, ej. CI,MD)",
	"reglas_trans.rechazos.tipos_movimiento":        "TRADCC - tipos de movimiento para abonos (ej. 5=abonos)",
	"reglas_trans.rechazos.codigos_transaccion":     "TRACDE - codigos de rechazo (ej. CR)",
	"liquidacion.dias_habiles_post_efectivo": "Dias habiles despues de la fecha efectiva ckscan para esperar respuesta SICOM",
	"liquidacion.agencias":                  "Por agencia: dias habiles extra (1=lunes desde viernes, 2=martes, etc.)",
	"tolerancia_monto":                  "Diferencia maxima en USD para considerar montos iguales",
}

func (s *Server) handleGetParametros(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"parametros": config.Global(),
		"help":       parametrosHelp,
		"path":       config.GlobalPath(),
	})
}

func (s *Server) handleGetParametrosDefaults(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"parametros": config.DefaultParametros(),
	})
}

func (s *Server) handlePutParametros(w http.ResponseWriter, r *http.Request) {
	var p config.Parametros
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeError(w, http.StatusBadRequest, "JSON invalido")
		return
	}
	p.Normalize()
	if err := p.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := config.SaveGlobal(&p); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"parametros": config.Global(),
		"message":    "Parametros guardados. Aplican a la proxima conciliacion.",
	})
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	p := config.Global()
	writeJSON(w, http.StatusOK, map[string]any{
		"tolerancia_monto": config.ToleranciaMonto(),
		"cuentas": map[string]string{
			"compensacion": p.Cuentas.Compensacion,
			"rechazos":     p.Cuentas.Rechazos,
		},
		"reglas_trans": p.ReglasTrans,
	})
}
