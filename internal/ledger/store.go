package ledger

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"compensa/internal/model"
	"compensa/internal/normalize"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS runs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	fecha_op TEXT NOT NULL,
	trans_file TEXT,
	ckscan_file TEXT,
	sicom_file TEXT,
	total_cargos TEXT,
	total_abonos TEXT,
	total_ckscan TEXT,
	total_sicom_aceptado TEXT,
	saldo_vivo TEXT,
	brecha TEXT,
	anomaly_count INTEGER,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS cheque_events (
	id TEXT NOT NULL,
	run_id INTEGER NOT NULL,
	cuenta_receptor TEXT,
	num_cheque INTEGER,
	monto TEXT,
	estado_ck TEXT,
	lifecycle TEXT,
	niu INTEGER,
	data_json TEXT,
	FOREIGN KEY (run_id) REFERENCES runs(id)
);
CREATE TABLE IF NOT EXISTS anomalies (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	run_id INTEGER NOT NULL,
	code TEXT,
	severity TEXT,
	message TEXT,
	entity_id TEXT,
	entity_type TEXT,
	details_json TEXT,
	resuelto INTEGER DEFAULT 0,
	nota TEXT,
	FOREIGN KEY (run_id) REFERENCES runs(id)
);
CREATE TABLE IF NOT EXISTS open_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	run_id INTEGER NOT NULL,
	fecha_op TEXT,
	entity_id TEXT,
	entity_type TEXT,
	monto TEXT,
	codigo TEXT,
	descripcion TEXT,
	resuelto INTEGER DEFAULT 0,
	nota TEXT,
	created_at TEXT,
	FOREIGN KEY (run_id) REFERENCES runs(id)
);
CREATE INDEX IF NOT EXISTS idx_open_items_resuelto ON open_items(resuelto);
CREATE INDEX IF NOT EXISTS idx_runs_fecha ON runs(fecha_op);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	return s.migrateData()
}

func (s *Store) SaveRun(result *model.ReconcileResult) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := tx.Exec(`
INSERT INTO runs (fecha_op, trans_file, ckscan_file, sicom_file,
	total_cargos, total_abonos, total_ckscan, total_sicom_aceptado,
	saldo_vivo, brecha, anomaly_count, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		result.FechaStr,
		result.TransFile,
		result.CkscanFile,
		result.SicomFile,
		result.Totals.TotalCargosTrans.StringFixed(2),
		result.Totals.TotalAbonosRechazo.StringFixed(2),
		result.Totals.TotalCkscanRegistrado.StringFixed(2),
		result.Totals.TotalSICOMAceptado.StringFixed(2),
		result.Totals.SaldoVivoContable.StringFixed(2),
		result.Totals.Brecha.StringFixed(2),
		len(result.Anomalies),
		now,
	)
	if err != nil {
		return 0, err
	}
	runID, _ := res.LastInsertId()

	for _, ev := range result.Events {
		data, _ := json.Marshal(ev)
		_, err = tx.Exec(`
INSERT INTO cheque_events (id, run_id, cuenta_receptor, num_cheque, monto, estado_ck, lifecycle, niu, data_json)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			ev.ID, runID, ev.CuentaReceptor, ev.NumCheque,
			ev.Monto.StringFixed(2), ev.EstadoCK, string(ev.Lifecycle), ev.NIU, string(data),
		)
		if err != nil {
			return 0, err
		}
	}

	for _, a := range result.Anomalies {
		details, _ := json.Marshal(a.Details)
		_, err = tx.Exec(`
INSERT INTO anomalies (run_id, code, severity, message, entity_id, entity_type, details_json)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
			runID, a.Code, string(a.Severity), a.Message, a.EntityID, a.EntityType, string(details),
		)
		if err != nil {
			return 0, err
		}

		if a.Severity == model.SeverityAlta || a.Severity == model.SeverityCritica {
			_, err = tx.Exec(`
INSERT INTO open_items (run_id, fecha_op, entity_id, entity_type, monto, codigo, descripcion, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				runID, result.FechaStr, a.EntityID, a.EntityType,
				lookupMonto(result, a), a.Code, a.Message, now,
			)
			if err != nil {
				return 0, err
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	result.RunID = runID
	return runID, nil
}

func lookupMonto(result *model.ReconcileResult, a model.Anomaly) string {
	if m, ok := a.Details["monto"]; ok {
		return m
	}
	for _, ev := range result.Events {
		if ev.ID == a.EntityID {
			return ev.Monto.StringFixed(2)
		}
	}
	return "0.00"
}

func (s *Store) ListOpenItems(since string) ([]model.OpenItem, error) {
	query := `SELECT id, run_id, fecha_op, entity_id, entity_type, monto, codigo, descripcion, resuelto, nota, created_at
FROM open_items WHERE resuelto = 0`
	args := []any{}
	if since != "" {
		query += ` AND fecha_op >= ?`
		args = append(args, since)
	}
	query += ` ORDER BY fecha_op, id`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []model.OpenItem
	for rows.Next() {
		var item model.OpenItem
		var fecha, created, nota sql.NullString
		var resuelto int
		var montoStr string
		if err := rows.Scan(&item.ID, &item.RunID, &fecha, &item.EntityID, &item.EntityType,
			&montoStr, &item.Codigo, &item.Descripcion, &resuelto, &nota, &created); err != nil {
			return nil, err
		}
		item.Monto, _ = normalize.Amount(montoStr)
		item.Resuelto = resuelto == 1
		item.Nota = nota.String
		if t, err := normalize.DateFromYYYYMMDD(fecha.String); err == nil {
			item.FechaOp = t
		}
		if t, err := time.Parse(time.RFC3339, created.String); err == nil {
			item.CreatedAt = t
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ResolveItem(id int64, nota string) error {
	_, err := s.db.Exec(`UPDATE open_items SET resuelto = 1, nota = ? WHERE id = ?`, nota, id)
	return err
}

func (s *Store) LatestRun() (*model.RunSummary, error) {
	row := s.db.QueryRow(`
SELECT id, fecha_op, total_cargos, brecha, anomaly_count, created_at
FROM runs ORDER BY id DESC LIMIT 1`)
	var sum model.RunSummary
	var fecha, cargos, brecha, created string
	var count int
	if err := row.Scan(&sum.ID, &fecha, &cargos, &brecha, &count, &created); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("no runs found")
		}
		return nil, err
	}
	sum.FechaStr = fecha
	sum.AnomalyCount = count
	sum.Totals.TotalCargosTrans, _ = normalize.Amount(cargos)
	sum.Brecha, _ = normalize.Amount(brecha)
	sum.Totals.Brecha = sum.Brecha
	if t, err := normalize.DateFromYYYYMMDD(fecha); err == nil {
		sum.FechaOp = t
	}
	if t, err := time.Parse(time.RFC3339, created); err == nil {
		sum.CreatedAt = t
	}
	return &sum, nil
}

func (s *Store) AnomaliesByRun(runID int64) ([]model.Anomaly, error) {
	rows, err := s.db.Query(`
SELECT code, severity, message, entity_id, entity_type, details_json
FROM anomalies WHERE run_id = ? ORDER BY severity, code`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Anomaly
	for rows.Next() {
		var a model.Anomaly
		var sev, detailsJSON string
		if err := rows.Scan(&a.Code, &sev, &a.Message, &a.EntityID, &a.EntityType, &detailsJSON); err != nil {
			return nil, err
		}
		a.Severity = model.Severity(sev)
		if detailsJSON != "" {
			_ = json.Unmarshal([]byte(detailsJSON), &a.Details)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) RunIDBySpec(spec string) (int64, error) {
	if spec == "latest" || spec == "" {
		sum, err := s.LatestRun()
		if err != nil {
			return 0, err
		}
		return sum.ID, nil
	}
	var id int64
	err := s.db.QueryRow(`SELECT id FROM runs WHERE fecha_op = ? ORDER BY id DESC LIMIT 1`, spec).Scan(&id)
	if err == sql.ErrNoRows {
		var parsed int64
		if _, scanErr := fmt.Sscan(spec, &parsed); scanErr == nil {
			return parsed, nil
		}
	}
	return id, err
}
