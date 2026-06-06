package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"compensa/internal/config"
	"compensa/internal/model"
)

func TestParamStoreSaveReloadAccessors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "parametros.json")
	if err := config.InitGlobal(path); err != nil {
		t.Fatal(err)
	}

	if config.CuentaCompensacion() != "1110030100210506" {
		t.Fatalf("compensacion: %s", config.CuentaCompensacion())
	}

	p := config.DefaultParametros()
	p.Cuentas.Compensacion = "9999999999999999"
	p.ReglasTrans.Compensacion.TiposMovimiento = []int{0, 1}
	if err := config.SaveGlobal(p); err != nil {
		t.Fatal(err)
	}
	if config.CuentaCompensacion() != "9999999999999999" {
		t.Fatalf("after save: %s", config.CuentaCompensacion())
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Fatal("expected file written")
	}

	p.Cuentas.Compensacion = "8888888888888888"
	if err := config.SaveParametros(path, p); err != nil {
		t.Fatal(err)
	}
	if err := config.ReloadGlobal(); err != nil {
		t.Fatal(err)
	}
	if config.CuentaCompensacion() != "8888888888888888" {
		t.Fatalf("after reload: %s", config.CuentaCompensacion())
	}
	if len(config.ReglaCompensacion().TiposMovimiento) != 2 {
		t.Fatalf("regla tipos: %v", config.ReglaCompensacion().TiposMovimiento)
	}
}

func TestReloadGlobalChangesFilter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "parametros.json")
	if err := config.InitGlobal(path); err != nil {
		t.Fatal(err)
	}

	p := config.DefaultParametros()
	p.ReglasTrans.Rechazos.CodigosTransaccion = []string{"XX"}
	if err := config.SaveGlobal(p); err != nil {
		t.Fatal(err)
	}

	rec := model.TransRecord{
		CuentaContable: config.CuentaRechazos(),
		TipoMov:        5,
		CodTrans:       "CR",
	}
	if config.MatchesRegla(rec, config.CuentaRechazos(), config.ReglaRechazos()) {
		t.Fatal("expected CR to not match XX-only rule")
	}

	p.ReglasTrans.Rechazos.CodigosTransaccion = []string{"CR"}
	if err := config.SaveGlobal(p); err != nil {
		t.Fatal(err)
	}
	if !config.MatchesRegla(rec, config.CuentaRechazos(), config.ReglaRechazos()) {
		t.Fatal("expected CR to match after rule change")
	}
}
