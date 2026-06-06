package service

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"compensa/internal/anomaly"
	"compensa/internal/config"
	"compensa/internal/ingest"
	"compensa/internal/ledger"
	"compensa/internal/match"
	"compensa/internal/model"
	"compensa/internal/normalize"
	"compensa/internal/reconcile"
	"compensa/internal/report"
)

type ReconcileInput struct {
	Date       string
	FechaStr   string
	TransPath  string
	CkscanPath string
	SicomPath  string
	TransName  string
	CkscanName string
	SicomName  string
}

type ReconcileOutput struct {
	Result *model.ReconcileResult
	RunID  int64
}

func Reconcile(cfg *config.Config, in ReconcileInput, store *ledger.Store) (*ReconcileOutput, error) {
	bicMap, err := normalize.LoadBICMap(cfg.BICMap)
	if err != nil {
		return nil, fmt.Errorf("bic map: %w", err)
	}

	ckscan, err := ingest.LoadCkscan(in.CkscanPath, bicMap)
	if err != nil {
		return nil, err
	}
	sicom, err := ingest.LoadSicom(in.SicomPath)
	if err != nil {
		return nil, err
	}
	trans, err := ingest.LoadTrans(in.TransPath)
	if err != nil {
		return nil, err
	}

	return reconcileRecords(cfg, in, ckscan, sicom, trans, store)
}

func ReconcileFromReaders(cfg *config.Config, date string, transR, ckscanR, sicomR io.Reader, transName, ckscanName, sicomName string, store *ledger.Store) (*ReconcileOutput, error) {
	transPath, transCleanup, err := writeTempReader(transR, "trans-*.csv")
	if err != nil {
		return nil, err
	}
	defer transCleanup()

	ckscanPath, ckscanCleanup, err := writeTempReader(ckscanR, "ckscan-*.csv")
	if err != nil {
		return nil, err
	}
	defer ckscanCleanup()

	sicomPath, sicomCleanup, err := writeTempReader(sicomR, "sicom-*.csv")
	if err != nil {
		return nil, err
	}
	defer sicomCleanup()

	in := ReconcileInput{
		Date:       date,
		TransPath:  transPath,
		CkscanPath: ckscanPath,
		SicomPath:  sicomPath,
		TransName:  transName,
		CkscanName: ckscanName,
		SicomName:  sicomName,
	}
	return Reconcile(cfg, in, store)
}

func reconcileRecords(cfg *config.Config, in ReconcileInput, ckscan []model.CkscanRecord, sicom []model.SicomRecord, trans []model.TransRecord, store *ledger.Store) (*ReconcileOutput, error) {
	if err := config.ReloadGlobal(); err != nil {
		return nil, fmt.Errorf("parametros: %w", err)
	}

	engine := match.NewEngine()
	result := engine.Run(ckscan, sicom, trans)

	fechaOp, err := normalize.DateFromYYYYMMDD(in.Date)
	if err != nil {
		return nil, fmt.Errorf("fecha invalida: %w", err)
	}

	result.FechaOp = fechaOp
	fechaStr := in.Date
	if in.FechaStr != "" {
		fechaStr = in.FechaStr
	}
	result.FechaStr = fechaStr
	result.TransFile = pickName(in.TransName, in.TransPath)
	result.CkscanFile = pickName(in.CkscanName, in.CkscanPath)
	result.SicomFile = pickName(in.SicomName, in.SicomPath)
	result.Totals = reconcile.ComputeTotals(trans, result.Events, sicom)

	reconcile.DeriveLifecycle(result.Events)
	anomaly.New().Run(result)

	runID, err := store.SaveRun(result)
	if err != nil {
		return nil, fmt.Errorf("guardar run: %w", err)
	}
	result.RunID = runID

	return &ReconcileOutput{Result: result, RunID: runID}, nil
}

func pickName(name, path string) string {
	if name != "" {
		return name
	}
	return path
}

func writeTempReader(r io.Reader, pattern string) (string, func(), error) {
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", nil, err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", nil, err
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", nil, err
	}
	return f.Name(), func() { os.Remove(f.Name()) }, nil
}

func WriteReports(result *model.ReconcileResult, outDir string) error {
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return err
	}
	jsonPath := filepath.Join(outDir, fmt.Sprintf("reconcile_%s.json", result.FechaStr))
	if err := report.WriteJSON(result, jsonPath); err != nil {
		return err
	}
	csvPath := filepath.Join(outDir, fmt.Sprintf("anomalias_%s.csv", result.FechaStr))
	if err := report.WriteAnomaliesCSV(result.Anomalies, csvPath); err != nil {
		return err
	}
	evPath := filepath.Join(outDir, fmt.Sprintf("cheques_%s.csv", result.FechaStr))
	return report.WriteEventsCSV(result.Events, evPath)
}
