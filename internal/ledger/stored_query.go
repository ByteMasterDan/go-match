package ledger

import (
	"strconv"
	"strings"

	"compensa/internal/model"
	"compensa/internal/normalize"
)

func (s *Store) QueryStoredRecords(q model.StoredRecordQuery) (*model.StoredRecordsResult, error) {
	if q.Limit <= 0 {
		q.Limit = 100
	}
	if q.Limit > 500 {
		q.Limit = 500
	}
	if q.Offset < 0 {
		q.Offset = 0
	}

	days, err := s.daysForRecordQuery(q)
	if err != nil {
		return nil, err
	}

	var all any
	switch q.Source {
	case model.SourceCkscan:
		all, err = s.collectCkscanRows(days, q.Q)
	case model.SourceSicom:
		all, err = s.collectSicomRows(days, q.Q)
	default:
		all, err = s.collectTransRows(days, q.Q)
	}
	if err != nil {
		return nil, err
	}

	return paginateStoredResult(q.Source, q.Limit, q.Offset, all), nil
}

func (s *Store) daysForRecordQuery(q model.StoredRecordQuery) ([]model.OperationalDay, error) {
	if q.Fecha != "" {
		day, err := s.GetOperationalDay(q.Fecha)
		if err != nil {
			return nil, err
		}
		return []model.OperationalDay{*day}, nil
	}
	return s.ListOperationalDaysBetween(q.From, q.To)
}

func (s *Store) collectTransRows(days []model.OperationalDay, q string) ([]model.StoredTransRow, error) {
	var out []model.StoredTransRow
	for _, day := range days {
		if day.TransRows == 0 {
			continue
		}
		records, err := s.LoadStoredTrans(day.FechaOp)
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			row := model.StoredTransRow{
				FechaOp:        day.FechaOp,
				RowNum:         r.RowNum,
				Lote:           r.Lote,
				Agencia:        r.Agencia,
				CuentaContable: r.CuentaContable,
				CuentaCliente:  r.CuentaCliente,
				CodTrans:       r.CodTrans,
				Descripcion:    r.Descripcion,
				Monto:          r.Monto.StringFixed(2),
				TipoMov:        r.TipoMov,
				NumCheque:      r.NumCheque,
			}
			if matchesStoredQuery(q, row.FechaOp, row.CuentaContable, row.CodTrans, row.Descripcion, row.Monto, strconv.FormatInt(row.NumCheque, 10), strconv.Itoa(row.Lote)) {
				out = append(out, row)
			}
		}
	}
	return out, nil
}

func (s *Store) collectCkscanRows(days []model.OperationalDay, q string) ([]model.StoredCkscanRow, error) {
	var out []model.StoredCkscanRow
	for _, day := range days {
		if day.CkscanRows == 0 {
			continue
		}
		records, err := s.LoadStoredCkscan(day.FechaOp)
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			row := model.StoredCkscanRow{
				FechaOp:        day.FechaOp,
				RowNum:         r.RowNum,
				CuentaReceptor: r.CuentaReceptor,
				NumCheque:      r.NumCheque,
				Monto:          r.Monto.StringFixed(2),
				Estado:         r.Estado,
				BIC:            r.BIC,
				NIU:            r.NIU,
				Banco:          r.Banco,
			}
			if matchesStoredQuery(q, row.FechaOp, row.CuentaReceptor, row.Estado, row.BIC, row.Monto, strconv.FormatInt(row.NumCheque, 10), strconv.FormatInt(row.NIU, 10)) {
				out = append(out, row)
			}
		}
	}
	return out, nil
}

func (s *Store) collectSicomRows(days []model.OperationalDay, q string) ([]model.StoredSicomRow, error) {
	var out []model.StoredSicomRow
	for _, day := range days {
		if day.SicomRows == 0 {
			continue
		}
		records, err := s.LoadStoredSicom(day.FechaOp)
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			row := model.StoredSicomRow{
				FechaOp:        day.FechaOp,
				RowNum:         r.RowNum,
				Secuencia:      r.Secuencia,
				CuentaReceptor: r.CuentaReceptor,
				Receptor:       r.Receptor,
				Monto:          r.Monto.StringFixed(2),
				Estado:         r.Estado,
				FechaEfectiva:  normalize.FormatDateYYYYMMDD(r.FechaEfectiva),
			}
			if matchesStoredQuery(q, row.FechaOp, row.CuentaReceptor, row.Receptor, row.Estado, row.Monto, strconv.FormatInt(row.Secuencia, 10)) {
				out = append(out, row)
			}
		}
	}
	return out, nil
}

func paginateStoredResult(source model.DataSource, limit, offset int, all any) *model.StoredRecordsResult {
	res := &model.StoredRecordsResult{
		Source: source,
		Limit:  limit,
		Offset: offset,
	}

	switch rows := all.(type) {
	case []model.StoredTransRow:
		res.Total = len(rows)
		res.Rows = slicePage(rows, offset, limit)
	case []model.StoredCkscanRow:
		res.Total = len(rows)
		res.Rows = slicePage(rows, offset, limit)
	case []model.StoredSicomRow:
		res.Total = len(rows)
		res.Rows = slicePage(rows, offset, limit)
	default:
		res.Rows = []any{}
	}
	if res.Rows == nil {
		res.Rows = []any{}
	}
	return res
}

func slicePage[T any](rows []T, offset, limit int) []T {
	if offset >= len(rows) {
		return []T{}
	}
	end := offset + limit
	if end > len(rows) {
		end = len(rows)
	}
	return rows[offset:end]
}

func matchesStoredQuery(q string, fields ...string) bool {
	q = strings.TrimSpace(strings.ToLower(q))
	if q == "" {
		return true
	}
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}
