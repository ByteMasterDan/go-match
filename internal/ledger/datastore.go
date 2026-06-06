package ledger

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"compensa/internal/model"
)

func (s *Store) migrateData() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS operational_days (
	fecha_op TEXT PRIMARY KEY,
	nota TEXT,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS stored_source (
	fecha_op TEXT NOT NULL,
	source TEXT NOT NULL,
	filename TEXT,
	row_count INTEGER NOT NULL DEFAULT 0,
	payload_json TEXT NOT NULL,
	loaded_at TEXT NOT NULL,
	PRIMARY KEY (fecha_op, source)
);
CREATE INDEX IF NOT EXISTS idx_stored_source_fecha ON stored_source(fecha_op);
`)
	return err
}

func (s *Store) ensureDay(fechaOp, nota string, tx *sql.Tx) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := tx.Exec(`
INSERT INTO operational_days (fecha_op, nota, created_at, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(fecha_op) DO UPDATE SET
	nota = COALESCE(NULLIF(excluded.nota, ''), operational_days.nota),
	updated_at = excluded.updated_at`,
		fechaOp, nota, now, now,
	)
	return err
}

func (s *Store) SaveSourceData(fechaOp string, source model.DataSource, filename string, payload any, nota string) (int, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	rowCount := 0
	switch v := payload.(type) {
	case []model.TransRecord:
		rowCount = len(v)
	case []model.CkscanRecord:
		rowCount = len(v)
	case []model.SicomRecord:
		rowCount = len(v)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if err := s.ensureDay(fechaOp, nota, tx); err != nil {
		return 0, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	_, err = tx.Exec(`
INSERT INTO stored_source (fecha_op, source, filename, row_count, payload_json, loaded_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(fecha_op, source) DO UPDATE SET
	filename = excluded.filename,
	row_count = excluded.row_count,
	payload_json = excluded.payload_json,
	loaded_at = excluded.loaded_at`,
		fechaOp, string(source), filename, rowCount, string(data), now,
	)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return rowCount, nil
}

func (s *Store) ListOperationalDays() ([]model.OperationalDay, error) {
	rows, err := s.db.Query(`
SELECT d.fecha_op, COALESCE(d.nota,''), d.updated_at,
	COALESCE(t.row_count,0), COALESCE(t.filename,''),
	COALESCE(c.row_count,0), COALESCE(c.filename,''),
	COALESCE(s.row_count,0), COALESCE(s.filename,'')
FROM operational_days d
LEFT JOIN stored_source t ON t.fecha_op = d.fecha_op AND t.source = 'trans'
LEFT JOIN stored_source c ON c.fecha_op = d.fecha_op AND c.source = 'ckscan'
LEFT JOIN stored_source s ON s.fecha_op = d.fecha_op AND s.source = 'sicom'
ORDER BY d.fecha_op DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOperationalDays(rows)
}

func (s *Store) ListOperationalDaysBetween(from, to string) ([]model.OperationalDay, error) {
	if from == "" && to == "" {
		return s.ListOperationalDays()
	}
	query := `
SELECT d.fecha_op, COALESCE(d.nota,''), d.updated_at,
	COALESCE(t.row_count,0), COALESCE(t.filename,''),
	COALESCE(c.row_count,0), COALESCE(c.filename,''),
	COALESCE(s.row_count,0), COALESCE(s.filename,'')
FROM operational_days d
LEFT JOIN stored_source t ON t.fecha_op = d.fecha_op AND t.source = 'trans'
LEFT JOIN stored_source c ON c.fecha_op = d.fecha_op AND c.source = 'ckscan'
LEFT JOIN stored_source s ON s.fecha_op = d.fecha_op AND s.source = 'sicom'
WHERE 1=1`
	args := []any{}
	if from != "" {
		query += ` AND d.fecha_op >= ?`
		args = append(args, from)
	}
	if to != "" {
		query += ` AND d.fecha_op <= ?`
		args = append(args, to)
	}
	query += ` ORDER BY d.fecha_op ASC`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOperationalDays(rows)
}

func scanOperationalDays(rows *sql.Rows) ([]model.OperationalDay, error) {
	var out []model.OperationalDay
	for rows.Next() {
		var day model.OperationalDay
		var updated, nota string
		if err := rows.Scan(&day.FechaOp, &nota, &updated,
			&day.TransRows, &day.TransFile,
			&day.CkscanRows, &day.CkscanFile,
			&day.SicomRows, &day.SicomFile); err != nil {
			return nil, err
		}
		day.Nota = nota
		day.Complete = day.TransRows > 0 && day.CkscanRows > 0 && day.SicomRows > 0
		if t, err := time.Parse(time.RFC3339, updated); err == nil {
			day.UpdatedAt = t
		}
		out = append(out, day)
	}
	return out, rows.Err()
}

func (s *Store) GetOperationalDay(fechaOp string) (*model.OperationalDay, error) {
	days, err := s.ListOperationalDays()
	if err != nil {
		return nil, err
	}
	for _, d := range days {
		if d.FechaOp == fechaOp {
			return &d, nil
		}
	}
	return nil, fmt.Errorf("fecha %s no encontrada", fechaOp)
}

func (s *Store) LoadStoredTrans(fechaOp string) ([]model.TransRecord, error) {
	return loadStored[model.TransRecord](s, fechaOp, model.SourceTrans)
}

func (s *Store) LoadStoredCkscan(fechaOp string) ([]model.CkscanRecord, error) {
	return loadStored[model.CkscanRecord](s, fechaOp, model.SourceCkscan)
}

func (s *Store) LoadStoredSicom(fechaOp string) ([]model.SicomRecord, error) {
	return loadStored[model.SicomRecord](s, fechaOp, model.SourceSicom)
}

func loadStored[T any](s *Store, fechaOp string, source model.DataSource) ([]T, error) {
	var payload string
	err := s.db.QueryRow(`
SELECT payload_json FROM stored_source WHERE fecha_op = ? AND source = ?`,
		fechaOp, string(source)).Scan(&payload)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("sin datos %s para fecha %s", source, fechaOp)
	}
	if err != nil {
		return nil, err
	}
	var out []T
	if err := json.Unmarshal([]byte(payload), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) HasCompleteDay(fechaOp string) (bool, error) {
	day, err := s.GetOperationalDay(fechaOp)
	if err != nil {
		return false, err
	}
	return day.Complete, nil
}

func (s *Store) DeleteOperationalDay(fechaOp string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM stored_source WHERE fecha_op = ?`, fechaOp); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM operational_days WHERE fecha_op = ?`, fechaOp); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteSource(fechaOp string, source model.DataSource) error {
	_, err := s.db.Exec(`DELETE FROM stored_source WHERE fecha_op = ? AND source = ?`, fechaOp, string(source))
	return err
}

func (s *Store) UpdateDayNota(fechaOp, nota string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`UPDATE operational_days SET nota = ?, updated_at = ? WHERE fecha_op = ?`, nota, now, fechaOp)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("fecha %s no encontrada", fechaOp)
	}
	return nil
}

func (s *Store) LoadMergedSources(from, to string) (*model.MergedStagingSources, error) {
	days, err := s.ListOperationalDaysBetween(from, to)
	if err != nil {
		return nil, err
	}
	out := &model.MergedStagingSources{}
	for _, day := range days {
		if !day.Complete {
			out.DaysSkipped = append(out.DaysSkipped, day.FechaOp)
			continue
		}
		trans, err := s.LoadStoredTrans(day.FechaOp)
		if err != nil {
			return nil, err
		}
		ckscan, err := s.LoadStoredCkscan(day.FechaOp)
		if err != nil {
			return nil, err
		}
		sicom, err := s.LoadStoredSicom(day.FechaOp)
		if err != nil {
			return nil, err
		}
		out.Trans = append(out.Trans, trans...)
		out.Ckscan = append(out.Ckscan, ckscan...)
		out.Sicom = append(out.Sicom, sicom...)
		out.DaysIncluded = append(out.DaysIncluded, day.FechaOp)
	}
	out.TransRows = len(out.Trans)
	out.CkscanRows = len(out.Ckscan)
	out.SicomRows = len(out.Sicom)
	return out, nil
}

func (s *Store) DeleteOperationalDaysBetween(from, to string) (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM stored_source WHERE fecha_op >= ? AND fecha_op <= ?`, from, to); err != nil {
		return 0, err
	}
	res, err := tx.Exec(`DELETE FROM operational_days WHERE fecha_op >= ? AND fecha_op <= ?`, from, to)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func (s *Store) DeleteOperationalDays(fechas []string) (int, error) {
	if len(fechas) == 0 {
		return 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	deleted := 0
	for _, fecha := range fechas {
		if _, err := tx.Exec(`DELETE FROM stored_source WHERE fecha_op = ?`, fecha); err != nil {
			return 0, err
		}
		res, err := tx.Exec(`DELETE FROM operational_days WHERE fecha_op = ?`, fecha)
		if err != nil {
			return 0, err
		}
		n, _ := res.RowsAffected()
		deleted += int(n)
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return deleted, nil
}

func (s *Store) DeleteAllStaging() (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM operational_days`).Scan(&count); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`DELETE FROM stored_source`); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`DELETE FROM operational_days`); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}
