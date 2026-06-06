package normalize_test

import (
	"testing"

	"compensa/internal/normalize"
)

func TestAccountScientific(t *testing.T) {
	got := normalize.Account("4.301E+12")
	want := "4301000000000"
	if got != want {
		t.Fatalf("Account(4.301E+12) = %q, want %q", got, want)
	}
}

func TestAmountWithComma(t *testing.T) {
	d, err := normalize.Amount("\"1,028.30\"")
	if err != nil {
		t.Fatal(err)
	}
	if d.StringFixed(2) != "1028.30" {
		t.Fatalf("got %s", d.StringFixed(2))
	}
}

func TestAccountsEqual(t *testing.T) {
	if !normalize.AccountsEqual("0012345", "12345") {
		t.Fatal("expected equal accounts")
	}
}

func TestAccountsMatchContableExcelRounding(t *testing.T) {
	canonical := "1110030100210506"
	csv := "1110030100210500"
	if !normalize.AccountsMatchContable(canonical, csv) {
		t.Fatalf("expected %s to match csv export %s", canonical, csv)
	}
	if !normalize.AccountsMatchContable("1110030200100000", "1110030200100000") {
		t.Fatal("expected exact match unchanged")
	}
}

func TestExtractChequeFromDesc(t *testing.T) {
	n := normalize.ExtractChequeFromDesc("06 CH.2031 MONTO RESERV.DIFIER")
	if n != 2031 {
		t.Fatalf("got %d", n)
	}
}

func TestIsSICOMAceptado(t *testing.T) {
	if !normalize.IsSICOMAceptado("Aceptado") {
		t.Fatal("expected aceptado")
	}
	if normalize.IsSICOMRechazado("Aceptado") {
		t.Fatal("should not be rechazado")
	}
}
