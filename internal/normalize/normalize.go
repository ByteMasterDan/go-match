package normalize

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

var chequeNumRe = regexp.MustCompile(`CH\.(\d+)`)

func Account(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || s == "0" {
		return "0"
	}
	if strings.ContainsAny(s, "eE") {
		f, err := strconv.ParseFloat(s, 64)
		if err == nil {
			return fmt.Sprintf("%.0f", f)
		}
	}
	s = strings.ReplaceAll(s, ",", "")
	s = strings.TrimLeft(s, "0")
	if s == "" {
		return "0"
	}
	return s
}

func AccountsEqual(a, b string) bool {
	return Account(a) == Account(b)
}

// AccountsMatchContable compara cuentas contables permitiendo la variante que
// produce Excel al exportar CSV (ultimo digito redondeado a 0 en cuentas largas).
func AccountsMatchContable(canonical, actual string) bool {
	a := Account(canonical)
	b := Account(actual)
	if a == b {
		return true
	}
	if len(a) != len(b) || len(a) < 16 {
		return false
	}
	if a[:len(a)-1] != b[:len(b)-1] {
		return false
	}
	return b[len(b)-1] == '0' && a[len(a)-1] != '0'
}

func Amount(s string) (decimal.Decimal, error) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\"", "")
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return decimal.Zero, nil
	}
	s = strings.ReplaceAll(s, ",", "")
	d, err := decimal.NewFromString(s)
	if err != nil {
		f, ferr := strconv.ParseFloat(s, 64)
		if ferr != nil {
			return decimal.Zero, fmt.Errorf("parse amount %q: %w", s, err)
		}
		return decimal.NewFromFloat(f), nil
	}
	return d, nil
}

func Int64(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if strings.ContainsAny(s, "eE") {
		f, err := strconv.ParseFloat(s, 64)
		if err == nil {
			return int64(math.Round(f))
		}
	}
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, ".", "")
	if s == "" {
		return 0
	}
	v, _ := strconv.ParseInt(s, 0, 64)
	return v
}

func Int(s string) int {
	return int(Int64(s))
}

func DateFromParts(anio, mes, dia int) time.Time {
	if anio < 100 {
		anio += 2000
	}
	return time.Date(anio, time.Month(mes), dia, 0, 0, 0, 0, time.UTC)
}

func DateFromYYYYMMDD(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if len(s) != 8 {
		return time.Time{}, fmt.Errorf("invalid date %q", s)
	}
	y, _ := strconv.Atoi(s[:4])
	m, _ := strconv.Atoi(s[4:6])
	d, _ := strconv.Atoi(s[6:8])
	return DateFromParts(y, m, d), nil
}

func FormatDateYYYYMMDD(t time.Time) string {
	return t.Format("20060102")
}

func ExtractChequeFromDesc(desc string) int64 {
	m := chequeNumRe.FindStringSubmatch(desc)
	if len(m) < 2 {
		return 0
	}
	return Int64(m[1])
}

func AmountsEqual(a, b decimal.Decimal, tolerance float64) bool {
	diff := a.Sub(b).Abs()
	tol := decimal.NewFromFloat(tolerance)
	return diff.LessThanOrEqual(tol)
}

func IsSICOMAceptado(estado string) bool {
	e := strings.ToLower(strings.TrimSpace(estado))
	return strings.Contains(e, "aceptado") || strings.Contains(e, "liquidado")
}

func IsSICOMRechazado(estado string) bool {
	e := strings.ToLower(strings.TrimSpace(estado))
	return strings.Contains(e, "rechazado") || strings.Contains(e, "negado") || strings.Contains(e, "cancelado")
}

func ChequeEventID(cuenta string, numCheque int64, monto decimal.Decimal, fecha time.Time) string {
	return fmt.Sprintf("%s|%d|%s|%s", Account(cuenta), numCheque, monto.StringFixed(2), FormatDateYYYYMMDD(fecha))
}

func SicomKey(cuenta string, monto decimal.Decimal, fecha time.Time, bic string) string {
	return fmt.Sprintf("%s|%s|%s|%s", Account(cuenta), monto.StringFixed(2), FormatDateYYYYMMDD(fecha), strings.ToUpper(bic))
}
