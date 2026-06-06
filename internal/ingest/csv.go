package ingest

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strings"

	"compensa/internal/model"
	"compensa/internal/normalize"
)

func readCSV(path string) ([][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readCSVFromReader(f)
}

func readCSVFromReader(r io.Reader) ([][]string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return parseCSVBytes(data)
}

func parseCSVBytes(data []byte) ([][]string, error) {
	text := string(data)
	comma := ','
	if strings.Count(text, ";") > strings.Count(text, ",") {
		comma = ';'
	}

	reader := csv.NewReader(strings.NewReader(text))
	reader.Comma = comma
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = true
	return reader.ReadAll()
}

func colIndex(header []string, names ...string) map[string]int {
	idx := make(map[string]int)
	for i, h := range header {
		key := strings.ToUpper(strings.TrimSpace(h))
		idx[key] = i
	}
	result := make(map[string]int)
	for _, name := range names {
		key := strings.ToUpper(name)
		if i, ok := idx[key]; ok {
			result[name] = i
		} else {
			result[name] = -1
		}
	}
	return result
}

func get(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

func LoadCkscan(path string, bicMap normalize.BICMap) ([]model.CkscanRecord, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, fmt.Errorf("ckscan: %w", err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("ckscan: empty file")
	}
	cols := colIndex(rows[0],
		"I11TRF", "I11ACC", "I11CKN", "I11AMT", "I11TYP", "I11BNK", "I11BRN",
		"I11TLR", "I11TME", "I11DTD", "I11DTM", "I11DTY", "I11NA2", "I11STS",
		"I11NIU", "I11RFN", "I11FES", "I11HES", "I11VEN",
	)

	var out []model.CkscanRecord
	for i := 1; i < len(rows); i++ {
		row := rows[i]
		monto, err := normalize.Amount(get(row, cols["I11AMT"]))
		if err != nil {
			return nil, fmt.Errorf("ckscan row %d: %w", i+1, err)
		}
		anio := normalize.Int(get(row, cols["I11DTY"]))
		mes := normalize.Int(get(row, cols["I11DTM"]))
		dia := normalize.Int(get(row, cols["I11DTD"]))
		banco := normalize.Int(get(row, cols["I11BNK"]))
		rec := model.CkscanRecord{
			RowNum:         i + 1,
			TipoCuenta:     normalize.Int(get(row, cols["I11TRF"])),
			CuentaReceptor: normalize.Account(get(row, cols["I11ACC"])),
			NumCheque:      normalize.Int64(get(row, cols["I11CKN"])),
			Monto:          monto,
			TipoCheque:     normalize.Int(get(row, cols["I11TYP"])),
			Banco:          banco,
			Agencia:        normalize.Int(get(row, cols["I11BRN"])),
			Cajero:         normalize.Int(get(row, cols["I11TLR"])),
			Hora:           normalize.Int(get(row, cols["I11TME"])),
			Dia:            dia,
			Mes:            mes,
			Anio:           anio,
			Nombre:         get(row, cols["I11NA2"]),
			Estado:         strings.ToUpper(get(row, cols["I11STS"])),
			NIU:            normalize.Int64(get(row, cols["I11NIU"])),
			RefCajero:      normalize.Int(get(row, cols["I11RFN"])),
			FechaEnvio:     normalize.Int(get(row, cols["I11FES"])),
			HoraEnvio:      normalize.Int(get(row, cols["I11HES"])),
			Ventana:        normalize.Int(get(row, cols["I11VEN"])),
			FechaOp:        normalize.DateFromParts(anio, mes, dia),
			BIC:            bicMap.Lookup(banco),
		}
		out = append(out, rec)
	}
	return out, nil
}

func LoadSicom(path string) ([]model.SicomRecord, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, fmt.Errorf("sicom: %w", err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("sicom: empty file")
	}
	cols := colIndex(rows[0],
		"numero", "tipo_item", "secuencia", "remitente", "receptor", "moneda",
		"monto", "fecha_efectiva", "cuenta_receptor", "codigo_err", "estado", "estado_compensacion",
	)

	var out []model.SicomRecord
	for i := 1; i < len(rows); i++ {
		row := rows[i]
		monto, err := normalize.Amount(get(row, cols["monto"]))
		if err != nil {
			return nil, fmt.Errorf("sicom row %d: %w", i+1, err)
		}
		fechaStr := get(row, cols["fecha_efectiva"])
		fecha, err := normalize.DateFromYYYYMMDD(fechaStr)
		if err != nil {
			return nil, fmt.Errorf("sicom row %d fecha: %w", i+1, err)
		}
		rec := model.SicomRecord{
			RowNum:             i + 1,
			Numero:             normalize.Int(get(row, cols["numero"])),
			TipoItem:           get(row, cols["tipo_item"]),
			Secuencia:          normalize.Int64(get(row, cols["secuencia"])),
			Remitente:          get(row, cols["remitente"]),
			Receptor:           strings.ToUpper(get(row, cols["receptor"])),
			Moneda:             get(row, cols["moneda"]),
			Monto:              monto,
			FechaEfectiva:      fecha,
			CuentaReceptor:     normalize.Account(get(row, cols["cuenta_receptor"])),
			CodigoErr:          get(row, cols["codigo_err"]),
			Estado:             get(row, cols["estado"]),
			EstadoCompensacion: get(row, cols["estado_compensacion"]),
		}
		out = append(out, rec)
	}
	return out, nil
}

func LoadTrans(path string) ([]model.TransRecord, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, fmt.Errorf("trans: %w", err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("trans: empty file")
	}
	cols := colIndex(rows[0],
		"TRABTH", "TRABRN", "TRACCY", "TRAGLN", "TRAACC", "TRABDY", "TRABDM", "TRABDD",
		"TRACDE", "TRANAR", "TRAAMT", "TRADCC", "TRAUSR", "TRACKN", "TRACCN", "TRACUN", "TRAMOD",
	)

	var out []model.TransRecord
	for i := 1; i < len(rows); i++ {
		row := rows[i]
		monto, err := normalize.Amount(get(row, cols["TRAAMT"]))
		if err != nil {
			return nil, fmt.Errorf("trans row %d: %w", i+1, err)
		}
		anio := normalize.Int(get(row, cols["TRABDY"]))
		mes := normalize.Int(get(row, cols["TRABDM"]))
		dia := normalize.Int(get(row, cols["TRABDD"]))
		rec := model.TransRecord{
			RowNum:         i + 1,
			Lote:           normalize.Int(get(row, cols["TRABTH"])),
			Agencia:        normalize.Int(get(row, cols["TRABRN"])),
			Moneda:         get(row, cols["TRACCY"]),
			CuentaContable: normalize.Account(get(row, cols["TRAGLN"])),
			CuentaCliente:  normalize.Int64(get(row, cols["TRAACC"])),
			Anio:           anio,
			Mes:            mes,
			Dia:            dia,
			CodTrans:       get(row, cols["TRACDE"]),
			Descripcion:    get(row, cols["TRANAR"]),
			Monto:          monto,
			TipoMov:        normalize.Int(get(row, cols["TRADCC"])),
			Usuario:        get(row, cols["TRAUSR"]),
			NumCheque:      normalize.Int64(get(row, cols["TRACKN"])),
			NumCliente:     normalize.Int64(get(row, cols["TRACUN"])),
			FechaOp:        normalize.DateFromParts(anio, mes, dia),
		}
		out = append(out, rec)
	}
	return out, nil
}
