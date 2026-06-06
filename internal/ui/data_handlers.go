package ui

import (
	"encoding/json"
	"net/http"
	"strconv"

	"compensa/internal/model"
	"compensa/internal/service"
)

func (s *Server) handleListDataDays(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	days, err := s.store.ListOperationalDaysBetween(from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if days == nil {
		days = []model.OperationalDay{}
	}

	complete := 0
	var totalTrans, totalCkscan, totalSicom int
	var minDate, maxDate string
	for _, d := range days {
		if d.Complete {
			complete++
		}
		totalTrans += d.TransRows
		totalCkscan += d.CkscanRows
		totalSicom += d.SicomRows
		if minDate == "" || d.FechaOp < minDate {
			minDate = d.FechaOp
		}
		if maxDate == "" || d.FechaOp > maxDate {
			maxDate = d.FechaOp
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"days": days,
		"summary": map[string]any{
			"total_days":    len(days),
			"complete_days": complete,
			"trans_rows":    totalTrans,
			"ckscan_rows":   totalCkscan,
			"sicom_rows":    totalSicom,
			"min_date":      minDate,
			"max_date":      maxDate,
		},
	})
}

func (s *Server) handleGetDataDay(w http.ResponseWriter, r *http.Request) {
	fecha := r.PathValue("fecha")
	day, err := s.store.GetOperationalDay(fecha)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, day)
}

func (s *Server) handleImportData(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "formulario invalido")
		return
	}
	fecha := r.FormValue("date")
	if fecha == "" {
		writeError(w, http.StatusBadRequest, "date requerida (YYYYMMDD)")
		return
	}
	nota := r.FormValue("nota")

	var results []service.ImportResult
	sources := []struct {
		field  string
		source model.DataSource
	}{
		{"trans", model.SourceTrans},
		{"ckscan", model.SourceCkscan},
		{"sicom", model.SourceSicom},
	}

	for _, src := range sources {
		file, header, err := r.FormFile(src.field)
		if err != nil {
			continue
		}
		res, err := service.ImportSource(s.cfg, s.store, fecha, src.source, header.Filename, file, nota)
		file.Close()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		results = append(results, *res)
	}

	if len(results) == 0 {
		writeError(w, http.StatusBadRequest, "sube al menos un archivo (trans, ckscan o sicom)")
		return
	}

	day, _ := s.store.GetOperationalDay(fecha)
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "Datos importados al almacen temporal",
		"results": results,
		"day":     day,
	})
}

func (s *Server) handleDeleteDataDay(w http.ResponseWriter, r *http.Request) {
	fecha := r.PathValue("fecha")
	if err := s.store.DeleteOperationalDay(fecha); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"message": "Dia eliminado del almacen temporal (corridas no afectadas)",
	})
}

func (s *Server) handleDeleteDataDays(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		writeError(w, http.StatusBadRequest, "from y to requeridos (YYYYMMDD)")
		return
	}
	if from > to {
		writeError(w, http.StatusBadRequest, "from no puede ser mayor que to")
		return
	}
	n, err := s.store.DeleteOperationalDaysBetween(from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"deleted": n,
		"message": "Staging eliminado del rango (corridas no afectadas)",
	})
}

func (s *Server) handleDeleteSelectedDays(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Fechas []string `json:"fechas"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Fechas) == 0 {
		writeError(w, http.StatusBadRequest, "fechas requeridas")
		return
	}
	n, err := s.store.DeleteOperationalDays(body.Fechas)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"deleted": n,
		"message": "Dias seleccionados eliminados del almacen temporal",
	})
}

func (s *Server) handleDeleteAllStaging(w http.ResponseWriter, r *http.Request) {
	n, err := s.store.DeleteAllStaging()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"deleted": n,
		"message": "Almacen temporal vaciado (corridas no afectadas)",
	})
}

func (s *Server) handleQueryStoredRecords(w http.ResponseWriter, r *http.Request) {
	source := model.DataSource(r.URL.Query().Get("source"))
	switch source {
	case model.SourceTrans, model.SourceCkscan, model.SourceSicom:
	default:
		writeError(w, http.StatusBadRequest, "source requerida: trans, ckscan o sicom")
		return
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	result, err := s.store.QueryStoredRecords(model.StoredRecordQuery{
		Source: source,
		Fecha:  r.URL.Query().Get("fecha"),
		From:   r.URL.Query().Get("from"),
		To:     r.URL.Query().Get("to"),
		Q:      r.URL.Query().Get("q"),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleReconcileFromDB(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Date string `json:"date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Date == "" {
		writeError(w, http.StatusBadRequest, "date requerida (YYYYMMDD)")
		return
	}

	out, err := service.ReconcileFromStore(s.cfg, body.Date, s.store)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	counts, _ := s.store.AnomalyCountsByRun(out.RunID)
	run, _ := s.store.GetRunByID(out.RunID)
	writeJSON(w, http.StatusOK, map[string]any{
		"run_id":  out.RunID,
		"run":     toRunDTO(*run, counts),
		"message": "Conciliacion desde almacen completada",
	})
}

func (s *Server) handleReconcileRangeFromDB(w http.ResponseWriter, r *http.Request) {
	var body struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.From == "" || body.To == "" {
		writeError(w, http.StatusBadRequest, "from y to requeridos (YYYYMMDD)")
		return
	}

	out, err := service.ReconcileRangeFromStore(s.cfg, body.From, body.To, s.store)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	counts, _ := s.store.AnomalyCountsByRun(out.RunID)
	run, _ := s.store.GetRunByID(out.RunID)
	writeJSON(w, http.StatusOK, map[string]any{
		"run_id":        out.RunID,
		"run":           toRunDTO(*run, counts),
		"days_included": out.DaysIncluded,
		"days_skipped":  out.DaysSkipped,
		"trans_rows":    out.TransRows,
		"ckscan_rows":   out.CkscanRows,
		"sicom_rows":    out.SicomRows,
		"message":       out.Message,
	})
}
