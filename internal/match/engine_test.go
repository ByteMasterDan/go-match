package match_test

import (
	"path/filepath"
	"testing"
	"time"

	"compensa/internal/config"
	"compensa/internal/match"
	"compensa/internal/model"

	"github.com/shopspring/decimal"
)

func initTestGlobal(t *testing.T) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "parametros.json")
	if err := config.InitGlobal(path); err != nil {
		t.Fatal(err)
	}
}

func TestLayer1Match(t *testing.T) {
	initTestGlobal(t)
	fecha := time.Date(2026, 5, 28, 0, 0, 0, 0, time.UTC)
	monto := decimal.NewFromFloat(386.10)

	ckscan := []model.CkscanRecord{{
		RowNum: 1, CuentaReceptor: "10602724", NumCheque: 1001,
		Monto: monto, Banco: 9, Estado: "S", FechaOp: fecha, BIC: "BACUSVSS",
	}}
	sicom := []model.SicomRecord{{
		RowNum: 1, Secuencia: 484495934, Receptor: "BACUSVSS",
		Monto: monto, FechaEfectiva: fecha, CuentaReceptor: "10602724", Estado: "Aceptado",
	}}

	result := match.NewEngine().Run(ckscan, sicom, nil)
	if len(result.Events) != 1 {
		t.Fatalf("events: %d", len(result.Events))
	}
	if result.Events[0].Sicom == nil {
		t.Fatal("expected sicom match")
	}
	if result.Events[0].Lifecycle != model.LifecycleLiquidado {
		t.Fatalf("lifecycle: %s", result.Events[0].Lifecycle)
	}
}

func TestLayer2RechazoMatch(t *testing.T) {
	initTestGlobal(t)
	fecha := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	monto := decimal.NewFromFloat(262.24)

	ckscan := []model.CkscanRecord{{
		RowNum: 1, CuentaReceptor: "999", NumCheque: 2031,
		Monto: monto, Estado: "R", FechaOp: fecha,
	}}
	trans := []model.TransRecord{{
		RowNum: 1, CuentaContable: "1110030200100000", TipoMov: 5,
		CodTrans: "CR", NumCheque: 2031, Monto: monto, FechaOp: fecha,
		Descripcion: "06 CH.2031 MONTO RESERV.DIFIER",
	}}

	result := match.NewEngine().Run(ckscan, nil, trans)
	if result.Events[0].TransRechazo == nil {
		t.Fatal("expected rechazo match")
	}
}
