package config_test

import (
	"testing"
	"time"

	"compensa/internal/config"
)

func TestExpectedLiquidacionFridayToMonday(t *testing.T) {
	path := t.TempDir() + "/parametros.json"
	if err := config.InitGlobal(path); err != nil {
		t.Fatal(err)
	}

	fri := time.Date(2026, 5, 29, 0, 0, 0, 0, time.UTC) // Friday
	got := config.ExpectedLiquidacionDate(fri, 9)
	want := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) // Monday
	if !got.Equal(want) {
		t.Fatalf("default +1 habil: got %s want %s", got.Format("20060102"), want.Format("20060102"))
	}
}

func TestExpectedLiquidacionAgencyTuesday(t *testing.T) {
	path := t.TempDir() + "/parametros.json"
	p := config.DefaultParametros()
	p.Liquidacion.Agencias["28"] = config.ReglaLiquidacionAgencia{DiasHabilesPostEfectivo: 2}
	if err := config.SaveParametros(path, p); err != nil {
		t.Fatal(err)
	}
	if err := config.InitGlobal(path); err != nil {
		t.Fatal(err)
	}

	fri := time.Date(2026, 5, 29, 0, 0, 0, 0, time.UTC)
	got := config.ExpectedLiquidacionDate(fri, 28)
	want := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC) // Tuesday
	if !got.Equal(want) {
		t.Fatalf("agencia 28 +2 habiles: got %s want %s", got.Format("20060102"), want.Format("20060102"))
	}
}

func TestLiquidacionVencida(t *testing.T) {
	path := t.TempDir() + "/parametros.json"
	if err := config.InitGlobal(path); err != nil {
		t.Fatal(err)
	}

	fri := time.Date(2026, 5, 29, 0, 0, 0, 0, time.UTC)
	mon := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	if config.LiquidacionVencida(fri, fri, 9) {
		t.Fatal("same day should not be vencida")
	}
	if !config.LiquidacionVencida(fri, mon, 9) {
		t.Fatal("monday should be vencida for friday cheque default rule")
	}
}
