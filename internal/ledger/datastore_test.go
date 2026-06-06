package ledger_test

import (
	"path/filepath"
	"testing"
	"time"

	"compensa/internal/config"
	"compensa/internal/ledger"
	"compensa/internal/model"
	"compensa/internal/service"

	"github.com/shopspring/decimal"
)

func openTestStore(t *testing.T) *ledger.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	store, err := ledger.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func initTestGlobal(t *testing.T) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "parametros.json")
	if err := config.InitGlobal(path); err != nil {
		t.Fatal(err)
	}
}

func seedCompleteDay(t *testing.T, store *ledger.Store, fecha string, n int) {
	t.Helper()
	trans := make([]model.TransRecord, n)
	ckscan := make([]model.CkscanRecord, n)
	sicom := make([]model.SicomRecord, n)
	for i := 0; i < n; i++ {
		trans[i] = model.TransRecord{RowNum: i + 1, CuentaContable: "1110030100210500", TipoMov: 0, Monto: decimal.NewFromInt(10)}
		ckscan[i] = model.CkscanRecord{RowNum: i + 1, NumCheque: int64(1000 + i), Monto: decimal.NewFromInt(10)}
		sicom[i] = model.SicomRecord{RowNum: i + 1, Monto: decimal.NewFromInt(10)}
	}
	if _, err := store.SaveSourceData(fecha, model.SourceTrans, "t.csv", trans, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveSourceData(fecha, model.SourceCkscan, "c.csv", ckscan, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveSourceData(fecha, model.SourceSicom, "s.csv", sicom, ""); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteAllStagingPreservesRuns(t *testing.T) {
	store := openTestStore(t)
	seedCompleteDay(t, store, "20260101", 1)

	runID, err := store.SaveRun(&model.ReconcileResult{
		FechaStr: "20260101",
		FechaOp:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}

	n, err := store.DeleteAllStaging()
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("deleted days: %d", n)
	}

	run, err := store.GetRunByID(runID)
	if err != nil {
		t.Fatal(err)
	}
	if run.ID != runID {
		t.Fatalf("run lost: %d", run.ID)
	}

	days, err := store.ListOperationalDays()
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 0 {
		t.Fatalf("staging not empty: %d", len(days))
	}
}

func TestLoadMergedSourcesSkipsIncomplete(t *testing.T) {
	store := openTestStore(t)
	seedCompleteDay(t, store, "20260101", 2)
	seedCompleteDay(t, store, "20260102", 1)
	if _, err := store.SaveSourceData("20260103", model.SourceTrans, "t.csv", []model.TransRecord{{RowNum: 1}}, ""); err != nil {
		t.Fatal(err)
	}

	merged, err := store.LoadMergedSources("20260101", "20260103")
	if err != nil {
		t.Fatal(err)
	}
	if len(merged.DaysIncluded) != 2 {
		t.Fatalf("included: %v", merged.DaysIncluded)
	}
	if len(merged.DaysSkipped) != 1 || merged.DaysSkipped[0] != "20260103" {
		t.Fatalf("skipped: %v", merged.DaysSkipped)
	}
	if merged.TransRows != 3 {
		t.Fatalf("trans rows: %d", merged.TransRows)
	}
}

func TestReconcileRangeFromStoreSingleRun(t *testing.T) {
	initTestGlobal(t)
	store := openTestStore(t)
	seedCompleteDay(t, store, "20260101", 1)
	seedCompleteDay(t, store, "20260102", 2)

	cfg := &config.Config{BICMap: "./datos_bancos_bic.csv", DB: ":memory:"}
	out, err := service.ReconcileRangeFromStore(cfg, "20260101", "20260102", store)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.DaysIncluded) != 2 {
		t.Fatalf("days: %v", out.DaysIncluded)
	}
	if out.TransRows != 3 {
		t.Fatalf("trans: %d", out.TransRows)
	}

	run, err := store.GetRunByID(out.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if run.FechaStr != "20260101-20260102" {
		t.Fatalf("fecha_str: %s", run.FechaStr)
	}

	runs, err := store.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs: %d", len(runs))
	}
}

func TestQueryStoredRecordsFilter(t *testing.T) {
	store := openTestStore(t)
	seedCompleteDay(t, store, "20260101", 1)

	res, err := store.QueryStoredRecords(model.StoredRecordQuery{
		Source: model.SourceTrans,
		Fecha:  "20260101",
		Q:      "111003",
		Limit:  50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 1 {
		t.Fatalf("total: %d", res.Total)
	}

	res2, err := store.QueryStoredRecords(model.StoredRecordQuery{
		Source: model.SourceTrans,
		Fecha:  "20260101",
		Q:      "NOEXISTE",
		Limit:  50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res2.Total != 0 {
		t.Fatalf("expected 0, got %d", res2.Total)
	}
}

func TestValidateDateRange(t *testing.T) {
	initTestGlobal(t)
	store := openTestStore(t)
	cfg := &config.Config{}
	if _, err := service.ReconcileRangeFromStore(cfg, "20260201", "20260101", store); err == nil {
		t.Fatal("expected from>to error")
	}
}
