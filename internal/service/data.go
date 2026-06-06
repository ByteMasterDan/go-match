package service

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"compensa/internal/config"
	"compensa/internal/ingest"
	"compensa/internal/ledger"
	"compensa/internal/model"
	"compensa/internal/normalize"
)

type ImportResult struct {
	FechaOp  string                `json:"fecha_op"`
	Source   model.DataSource      `json:"source"`
	Filename string                `json:"filename"`
	Rows     int                   `json:"rows"`
	Day      *model.OperationalDay `json:"day,omitempty"`
}

func ImportSource(cfg *config.Config, store *ledger.Store, fechaOp string, source model.DataSource, filename string, r io.Reader, nota string) (*ImportResult, error) {
	if err := config.ReloadGlobal(); err != nil {
		return nil, fmt.Errorf("parametros: %w", err)
	}

	if _, err := normalize.DateFromYYYYMMDD(fechaOp); err != nil {
		return nil, fmt.Errorf("fecha invalida: %w", err)
	}

	bicMap, err := normalize.LoadBICMap(cfg.BICMap)
	if err != nil {
		return nil, fmt.Errorf("bic map: %w", err)
	}

	var rowCount int
	switch source {
	case model.SourceTrans:
		records, err := ingest.LoadTransFromReader(r)
		if err != nil {
			return nil, err
		}
		rowCount, err = store.SaveSourceData(fechaOp, source, filename, records, nota)
		if err != nil {
			return nil, err
		}
	case model.SourceCkscan:
		records, err := ingest.LoadCkscanFromReader(r, bicMap)
		if err != nil {
			return nil, err
		}
		rowCount, err = store.SaveSourceData(fechaOp, source, filename, records, nota)
		if err != nil {
			return nil, err
		}
	case model.SourceSicom:
		records, err := ingest.LoadSicomFromReader(r)
		if err != nil {
			return nil, err
		}
		rowCount, err = store.SaveSourceData(fechaOp, source, filename, records, nota)
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("fuente desconocida: %s", source)
	}

	day, _ := store.GetOperationalDay(fechaOp)
	return &ImportResult{
		FechaOp:  fechaOp,
		Source:   source,
		Filename: filename,
		Rows:     rowCount,
		Day:      day,
	}, nil
}

func ImportFromPaths(cfg *config.Config, store *ledger.Store, fechaOp, nota, transPath, ckscanPath, sicomPath string) ([]ImportResult, error) {
	var results []ImportResult
	type item struct {
		path   string
		source model.DataSource
	}
	items := []item{}
	if transPath != "" {
		items = append(items, item{transPath, model.SourceTrans})
	}
	if ckscanPath != "" {
		items = append(items, item{ckscanPath, model.SourceCkscan})
	}
	if sicomPath != "" {
		items = append(items, item{sicomPath, model.SourceSicom})
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("indique al menos un archivo")
	}
	for _, it := range items {
		f, err := os.Open(it.path)
		if err != nil {
			return nil, err
		}
		res, err := ImportSource(cfg, store, fechaOp, it.source, filepath.Base(it.path), f, nota)
		f.Close()
		if err != nil {
			return nil, err
		}
		results = append(results, *res)
	}
	return results, nil
}

func ReconcileFromStore(cfg *config.Config, date string, store *ledger.Store) (*ReconcileOutput, error) {
	ok, err := store.HasCompleteDay(date)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("fecha %s no tiene los 3 archivos cargados (trans, ckscan, sicom)", date)
	}

	trans, err := store.LoadStoredTrans(date)
	if err != nil {
		return nil, err
	}
	ckscan, err := store.LoadStoredCkscan(date)
	if err != nil {
		return nil, err
	}
	sicom, err := store.LoadStoredSicom(date)
	if err != nil {
		return nil, err
	}

	day, _ := store.GetOperationalDay(date)
	in := ReconcileInput{
		Date:       date,
		TransName:  day.TransFile,
		CkscanName: day.CkscanFile,
		SicomName:  day.SicomFile,
	}
	if in.TransName == "" {
		in.TransName = "db://trans/" + date
	}
	if in.CkscanName == "" {
		in.CkscanName = "db://ckscan/" + date
	}
	if in.SicomName == "" {
		in.SicomName = "db://sicom/" + date
	}

	return reconcileRecords(cfg, in, ckscan, sicom, trans, store)
}

type ReconcileRangeOutput struct {
	RunID        int64    `json:"run_id"`
	DaysIncluded []string `json:"days_included"`
	DaysSkipped  []string `json:"days_skipped"`
	TransRows    int      `json:"trans_rows"`
	CkscanRows   int      `json:"ckscan_rows"`
	SicomRows    int      `json:"sicom_rows"`
	Message      string   `json:"message"`
}

func ReconcileRangeFromStore(cfg *config.Config, from, to string, store *ledger.Store) (*ReconcileRangeOutput, error) {
	if err := validateDateRange(from, to); err != nil {
		return nil, err
	}

	merged, err := store.LoadMergedSources(from, to)
	if err != nil {
		return nil, err
	}
	if len(merged.DaysIncluded) == 0 {
		return nil, fmt.Errorf("ningun dia completo (trans+ckscan+sicom) entre %s y %s", from, to)
	}

	rangeLabel := from + "-" + to
	in := ReconcileInput{
		Date:       from,
		FechaStr:   rangeLabel,
		TransName:  "db://rango/" + rangeLabel + "/trans",
		CkscanName: "db://rango/" + rangeLabel + "/ckscan",
		SicomName:  "db://rango/" + rangeLabel + "/sicom",
	}

	out, err := reconcileRecords(cfg, in, merged.Ckscan, merged.Sicom, merged.Trans, store)
	if err != nil {
		return nil, err
	}

	msg := fmt.Sprintf("Conciliacion fusionada %s: %d dias, %d anomalias",
		rangeLabel, len(merged.DaysIncluded), len(out.Result.Anomalies))
	if len(merged.DaysSkipped) > 0 {
		msg += fmt.Sprintf(" (%d dias omitidos por incompletos)", len(merged.DaysSkipped))
	}

	return &ReconcileRangeOutput{
		RunID:        out.RunID,
		DaysIncluded: merged.DaysIncluded,
		DaysSkipped:  merged.DaysSkipped,
		TransRows:    merged.TransRows,
		CkscanRows:   merged.CkscanRows,
		SicomRows:    merged.SicomRows,
		Message:      msg,
	}, nil
}

func validateDateRange(from, to string) error {
	if _, err := normalize.DateFromYYYYMMDD(from); err != nil {
		return fmt.Errorf("from invalida: %w", err)
	}
	if _, err := normalize.DateFromYYYYMMDD(to); err != nil {
		return fmt.Errorf("to invalida: %w", err)
	}
	if from > to {
		return fmt.Errorf("from (%s) no puede ser mayor que to (%s)", from, to)
	}
	return nil
}
