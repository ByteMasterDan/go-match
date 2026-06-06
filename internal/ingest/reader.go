package ingest

import (
	"fmt"
	"io"
	"strings"

	"compensa/internal/model"
	"compensa/internal/normalize"
)

func LoadTransFromReader(r io.Reader) ([]model.TransRecord, error) {
	rows, err := readCSVFromReader(r)
	if err != nil {
		return nil, fmt.Errorf("trans: %w", err)
	}
	return parseTransRows(rows)
}

func LoadCkscanFromReader(r io.Reader, bicMap normalize.BICMap) ([]model.CkscanRecord, error) {
	rows, err := readCSVFromReader(r)
	if err != nil {
		return nil, fmt.Errorf("ckscan: %w", err)
	}
	return parseCkscanRows(rows, bicMap)
}

func LoadSicomFromReader(r io.Reader) ([]model.SicomRecord, error) {
	rows, err := readCSVFromReader(r)
	if err != nil {
		return nil, fmt.Errorf("sicom: %w", err)
	}
	return parseSicomRows(rows)
}

func parseTransRows(rows [][]string) ([]model.TransRecord, error) {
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
		out = append(out, model.TransRecord{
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
		})
	}
	return out, nil
}

func parseCkscanRows(rows [][]string, bicMap normalize.BICMap) ([]model.CkscanRecord, error) {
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
		out = append(out, model.CkscanRecord{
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
		})
	}
	return out, nil
}

func parseSicomRows(rows [][]string) ([]model.SicomRecord, error) {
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
		out = append(out, model.SicomRecord{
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
		})
	}
	return out, nil
}
