package config

import (
	"testing"

	"compensa/internal/model"
)

func TestMatchesReglaAllCodigos(t *testing.T) {
	regla := ReglaTrans{TiposMovimiento: []int{0}, CodigosTransaccion: []string{}}
	t1 := model.TransRecord{CuentaContable: "1110030100210500", TipoMov: 0, CodTrans: "CI"}
	if !MatchesRegla(t1, "1110030100210506", regla) {
		t.Fatal("expected match with empty codigos list and excel-rounded csv account")
	}
}

func TestMatchesReglaFilterCodigo(t *testing.T) {
	regla := ReglaTrans{TiposMovimiento: []int{5}, CodigosTransaccion: []string{"CR"}}
	ok := model.TransRecord{CuentaContable: "1110030200100000", TipoMov: 5, CodTrans: "CR"}
	bad := model.TransRecord{CuentaContable: "1110030200100000", TipoMov: 5, CodTrans: "CI"}
	if !MatchesRegla(ok, "1110030200100000", regla) {
		t.Fatal("expected CR match")
	}
	if MatchesRegla(bad, "1110030200100000", regla) {
		t.Fatal("expected CI to not match")
	}
}

func TestParametrosValidate(t *testing.T) {
	p := DefaultParametros()
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	p.Cuentas.Compensacion = ""
	if err := p.Validate(); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestLoadParametrosCreatesDefault(t *testing.T) {
	path := t.TempDir() + "/parametros.json"
	p, err := LoadParametros(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.Cuentas.Compensacion != "1110030100210506" {
		t.Fatalf("got %s", p.Cuentas.Compensacion)
	}
}
