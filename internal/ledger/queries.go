package ledger

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"compensa/internal/model"
	"compensa/internal/normalize"
)

type EventFilters struct {
	Lifecycle string
	Query     string
}

func (s *Store) ListRuns(limit int) ([]model.RunSummary, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.Query(`
SELECT id, fecha_op, total_cargos, total_abonos, total_ckscan, total_sicom_aceptado,
	saldo_vivo, brecha, anomaly_count, created_at
FROM runs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.RunSummary
	for rows.Next() {
		sum, err := scanRunSummary(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sum)
	}
	return out, rows.Err()
}

func (s *Store) GetRunByID(id int64) (*model.RunSummary, error) {
	row := s.db.QueryRow(`
SELECT id, fecha_op, total_cargos, total_abonos, total_ckscan, total_sicom_aceptado,
	saldo_vivo, brecha, anomaly_count, created_at
FROM runs WHERE id = ?`, id)
	sum, err := scanRunSummaryRow(row)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("run %d no encontrado", id)
	}
	return sum, err
}

func scanRunSummary(rows *sql.Rows) (model.RunSummary, error) {
	var sum model.RunSummary
	var fecha, cargos, abonos, ckscan, sicom, saldo, brecha, created string
	var count int
	if err := rows.Scan(&sum.ID, &fecha, &cargos, &abonos, &ckscan, &sicom, &saldo, &brecha, &count, &created); err != nil {
		return sum, err
	}
	return populateRunSummary(sum, fecha, cargos, abonos, ckscan, sicom, saldo, brecha, count, created)
}

func scanRunSummaryRow(row *sql.Row) (*model.RunSummary, error) {
	var sum model.RunSummary
	var fecha, cargos, abonos, ckscan, sicom, saldo, brecha, created string
	var count int
	if err := row.Scan(&sum.ID, &fecha, &cargos, &abonos, &ckscan, &sicom, &saldo, &brecha, &count, &created); err != nil {
		return nil, err
	}
	out, err := populateRunSummary(sum, fecha, cargos, abonos, ckscan, sicom, saldo, brecha, count, created)
	return &out, err
}

func populateRunSummary(sum model.RunSummary, fecha, cargos, abonos, ckscan, sicom, saldo, brecha string, count int, created string) (model.RunSummary, error) {
	sum.FechaStr = fecha
	sum.AnomalyCount = count
	sum.Totals.TotalCargosTrans, _ = normalize.Amount(cargos)
	sum.Totals.TotalAbonosRechazo, _ = normalize.Amount(abonos)
	sum.Totals.TotalCkscanRegistrado, _ = normalize.Amount(ckscan)
	sum.Totals.TotalSICOMAceptado, _ = normalize.Amount(sicom)
	sum.Totals.SaldoVivoContable, _ = normalize.Amount(saldo)
	sum.Brecha, _ = normalize.Amount(brecha)
	sum.Totals.Brecha = sum.Brecha
	if t, err := normalize.DateFromYYYYMMDD(fecha); err == nil {
		sum.FechaOp = t
	}
	if t, err := time.Parse(time.RFC3339, created); err == nil {
		sum.CreatedAt = t
	}
	return sum, nil
}

func (s *Store) EventsByRun(runID int64, f EventFilters) ([]model.ChequeEvent, error) {
	query := `SELECT data_json FROM cheque_events WHERE run_id = ?`
	args := []any{runID}
	if f.Lifecycle != "" {
		query += ` AND lifecycle = ?`
		args = append(args, f.Lifecycle)
	}
	query += ` ORDER BY num_cheque`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.ChequeEvent
	q := strings.ToLower(strings.TrimSpace(f.Query))
	for rows.Next() {
		var dataJSON string
		if err := rows.Scan(&dataJSON); err != nil {
			return nil, err
		}
		var ev model.ChequeEvent
		if err := json.Unmarshal([]byte(dataJSON), &ev); err != nil {
			continue
		}
		if q != "" && !eventMatchesQuery(ev, q) {
			continue
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func eventMatchesQuery(ev model.ChequeEvent, q string) bool {
	fields := []string{
		ev.CuentaReceptor,
		ev.ID,
		string(ev.Lifecycle),
		ev.EstadoCK,
		fmt.Sprintf("%d", ev.NumCheque),
		fmt.Sprintf("%d", ev.NIU),
		ev.Monto.StringFixed(2),
	}
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

func (s *Store) GetEventDetail(runID int64, eventID string) (*model.ChequeEvent, error) {
	row := s.db.QueryRow(`SELECT data_json FROM cheque_events WHERE run_id = ? AND id = ?`, runID, eventID)
	var dataJSON string
	if err := row.Scan(&dataJSON); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("evento no encontrado")
		}
		return nil, err
	}
	var ev model.ChequeEvent
	if err := json.Unmarshal([]byte(dataJSON), &ev); err != nil {
		return nil, err
	}
	return &ev, nil
}

func (s *Store) AnomalyCountsByRun(runID int64) (map[string]int, error) {
	rows, err := s.db.Query(`SELECT severity, COUNT(*) FROM anomalies WHERE run_id = ? GROUP BY severity`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := make(map[string]int)
	for rows.Next() {
		var sev string
		var n int
		if err := rows.Scan(&sev, &n); err != nil {
			return nil, err
		}
		counts[sev] = n
	}
	return counts, rows.Err()
}

func (s *Store) AnomaliesByRunFiltered(runID int64, severity, code string) ([]model.Anomaly, error) {
	all, err := s.AnomaliesByRun(runID)
	if err != nil {
		return nil, err
	}
	var out []model.Anomaly
	for _, a := range all {
		if severity != "" && string(a.Severity) != severity {
			continue
		}
		if code != "" && a.Code != code {
			continue
		}
		out = append(out, a)
	}
	return out, nil
}
