package ui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"compensa/internal/ledger"
	"compensa/internal/model"
	"compensa/internal/service"

	"github.com/shopspring/decimal"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	runs, err := s.store.ListRuns(limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]runDTO, 0, len(runs))
	for _, run := range runs {
		out = append(out, toRunDTO(run, nil))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id invalido")
		return
	}
	run, err := s.store.GetRunByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	counts, _ := s.store.AnomalyCountsByRun(id)
	writeJSON(w, http.StatusOK, toRunDTO(*run, counts))
}

func (s *Server) handleRunAnomalies(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id invalido")
		return
	}
	severity := r.URL.Query().Get("severity")
	code := r.URL.Query().Get("code")
	search := strings.ToLower(r.URL.Query().Get("q"))

	anomalies, err := s.store.AnomaliesByRunFiltered(id, severity, code)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if search != "" {
		var filtered []model.Anomaly
		for _, a := range anomalies {
			if strings.Contains(strings.ToLower(a.Message), search) ||
				strings.Contains(strings.ToLower(a.Code), search) ||
				strings.Contains(strings.ToLower(a.EntityID), search) {
				filtered = append(filtered, a)
			}
		}
		anomalies = filtered
	}
	writeJSON(w, http.StatusOK, anomalies)
}

func (s *Server) handleRunEvents(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id invalido")
		return
	}
	events, err := s.store.EventsByRun(id, ledger.EventFilters{
		Lifecycle: r.URL.Query().Get("lifecycle"),
		Query:     r.URL.Query().Get("q"),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]eventDTO, 0, len(events))
	for _, ev := range events {
		out = append(out, toEventDTO(ev))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleEventDetail(w http.ResponseWriter, r *http.Request) {
	runID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "run id invalido")
		return
	}
	eventID := r.PathValue("eventId")
	ev, err := s.store.GetEventDetail(runID, eventID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

func (s *Server) handleOpenItems(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListOpenItems(r.URL.Query().Get("since"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleResolveItem(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id invalido")
		return
	}
	var body struct {
		Nota string `json:"nota"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Nota == "" {
		writeError(w, http.StatusBadRequest, "nota requerida")
		return
	}
	if err := s.store.ResolveItem(id, body.Nota); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReconcile(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "formulario invalido")
		return
	}
	date := r.FormValue("date")
	if date == "" {
		writeError(w, http.StatusBadRequest, "date requerida (YYYYMMDD)")
		return
	}

	transFile, transHeader, err := r.FormFile("trans")
	if err != nil {
		writeError(w, http.StatusBadRequest, "archivo trans requerido")
		return
	}
	defer transFile.Close()

	ckscanFile, ckscanHeader, err := r.FormFile("ckscan")
	if err != nil {
		writeError(w, http.StatusBadRequest, "archivo ckscan requerido")
		return
	}
	defer ckscanFile.Close()

	sicomFile, sicomHeader, err := r.FormFile("sicom")
	if err != nil {
		writeError(w, http.StatusBadRequest, "archivo sicom requerido")
		return
	}
	defer sicomFile.Close()

	out, err := service.ReconcileFromReaders(
		s.cfg, date,
		transFile, ckscanFile, sicomFile,
		transHeader.Filename, ckscanHeader.Filename, sicomHeader.Filename,
		s.store,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	counts, _ := s.store.AnomalyCountsByRun(out.RunID)
	run, _ := s.store.GetRunByID(out.RunID)
	dto := toRunDTO(*run, counts)
	writeJSON(w, http.StatusOK, map[string]any{
		"run_id":  out.RunID,
		"run":     dto,
		"message": fmt.Sprintf("Conciliacion completada: %d anomalias", len(out.Result.Anomalies)),
	})
}

type totalsDTO struct {
	TotalCargosTrans      string `json:"total_cargos_trans"`
	TotalAbonosRechazo    string `json:"total_abonos_rechazo"`
	TotalCkscanRegistrado string `json:"total_ckscan_registrado"`
	TotalSICOMAceptado    string `json:"total_sicom_aceptado"`
	SaldoVivoContable     string `json:"saldo_vivo_contable"`
	Brecha                string `json:"brecha"`
}

type runDTO struct {
	ID            int64          `json:"id"`
	FechaStr      string         `json:"fecha_str"`
	FechaOp       string         `json:"fecha_op"`
	AnomalyCount  int            `json:"anomaly_count"`
	Brecha        string         `json:"brecha"`
	BrechaOK      bool           `json:"brecha_ok"`
	Totals        totalsDTO      `json:"totals"`
	AnomalyCounts map[string]int `json:"anomaly_counts,omitempty"`
	CreatedAt     string         `json:"created_at,omitempty"`
}

func toRunDTO(run model.RunSummary, counts map[string]int) runDTO {
	tol := decimal.NewFromFloat(0.01)
	brechaOK := run.Brecha.Abs().LessThanOrEqual(tol)
	created := ""
	if !run.CreatedAt.IsZero() {
		created = run.CreatedAt.Format("2006-01-02 15:04")
	}
	return runDTO{
		ID:           run.ID,
		FechaStr:     run.FechaStr,
		FechaOp:      run.FechaOp.Format("2006-01-02"),
		AnomalyCount: run.AnomalyCount,
		Brecha:       run.Brecha.StringFixed(2),
		BrechaOK:     brechaOK,
		Totals: totalsDTO{
			TotalCargosTrans:      run.Totals.TotalCargosTrans.StringFixed(2),
			TotalAbonosRechazo:    run.Totals.TotalAbonosRechazo.StringFixed(2),
			TotalCkscanRegistrado: run.Totals.TotalCkscanRegistrado.StringFixed(2),
			TotalSICOMAceptado:    run.Totals.TotalSICOMAceptado.StringFixed(2),
			SaldoVivoContable:     run.Totals.SaldoVivoContable.StringFixed(2),
			Brecha:                run.Brecha.StringFixed(2),
		},
		AnomalyCounts: counts,
		CreatedAt:     created,
	}
}

type eventDTO struct {
	ID             string `json:"id"`
	CuentaReceptor string `json:"cuenta_receptor"`
	NumCheque      int64  `json:"num_cheque"`
	Monto          string `json:"monto"`
	EstadoCK       string `json:"estado_ck"`
	Lifecycle      string `json:"lifecycle"`
	NIU            int64  `json:"niu"`
	SicomEstado    string `json:"sicom_estado"`
	TransCargo     bool   `json:"trans_cargo"`
	TransRechazo   bool   `json:"trans_rechazo"`
	AnomalyCount   int    `json:"anomaly_count"`
}

func toEventDTO(ev model.ChequeEvent) eventDTO {
	d := eventDTO{
		ID:             ev.ID,
		CuentaReceptor: ev.CuentaReceptor,
		NumCheque:      ev.NumCheque,
		Monto:          ev.Monto.StringFixed(2),
		EstadoCK:       ev.EstadoCK,
		Lifecycle:      string(ev.Lifecycle),
		NIU:            ev.NIU,
		TransCargo:     ev.TransCargo != nil,
		TransRechazo:   ev.TransRechazo != nil,
		AnomalyCount:   len(ev.Anomalies),
	}
	if ev.Sicom != nil {
		d.SicomEstado = ev.Sicom.Record.Estado
	}
	return d
}
