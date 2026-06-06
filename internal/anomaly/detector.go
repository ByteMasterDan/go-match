package anomaly

import (
	"fmt"
	"strconv"
	"time"

	"compensa/internal/config"
	"compensa/internal/model"
	"compensa/internal/normalize"

	"github.com/shopspring/decimal"
)

type Detector struct{}

func New() *Detector {
	return &Detector{}
}

func (d *Detector) Run(result *model.ReconcileResult) {
	var all []model.Anomaly

	for i := range result.Events {
		ev := &result.Events[i]
		all = append(all, d.checkEvent(ev, result.FechaOp)...)
	}

	for _, s := range result.OrphanSicom {
		all = append(all, model.Anomaly{
			Code:       "SICOM_SIN_CKSCAN",
			Severity:   model.SeverityAlta,
			Message:    fmt.Sprintf("SICOM secuencia %d sin par en ckscan", s.Secuencia),
			EntityID:   strconv.FormatInt(s.Secuencia, 10),
			EntityType: "sicom",
			Details: map[string]string{
				"cuenta": normalize.Account(s.CuentaReceptor),
				"monto":  s.Monto.StringFixed(2),
				"estado": s.Estado,
			},
		})
	}

	for _, t := range result.OrphanTrans {
		code := "TRANS_SIN_CKSCAN"
		if config.MatchesRegla(t, config.CuentaRechazos(), config.ReglaRechazos()) {
			code = "ABONO_TRANS_SIN_RECHAZO"
		}
		all = append(all, model.Anomaly{
			Code:       code,
			Severity:   model.SeverityMedia,
			Message:    fmt.Sprintf("Trans fila %d sin par en ckscan (lote %d)", t.RowNum, t.Lote),
			EntityID:   strconv.Itoa(t.RowNum),
			EntityType: "trans",
			Details: map[string]string{
				"cuenta": t.CuentaContable,
				"monto":  t.Monto.StringFixed(2),
				"desc":   t.Descripcion,
			},
		})
	}

	for _, batch := range result.UnresolvedBatches {
		all = append(all, model.Anomaly{
			Code:       "COMPUESTO_NO_RESUELTO",
			Severity:   model.SeverityAlta,
			Message:    fmt.Sprintf("Lote trans %d (agencia %d) por %s USD no descompone en cheques", batch.Lote, batch.Agencia, batch.Total.StringFixed(2)),
			EntityID:   fmt.Sprintf("lote-%d-%s", batch.Lote, batch.Fecha),
			EntityType: "trans_batch",
			Details: map[string]string{
				"lote":    strconv.Itoa(batch.Lote),
				"agencia": strconv.Itoa(batch.Agencia),
				"fecha":   batch.Fecha,
				"monto":   batch.Total.StringFixed(2),
			},
		})
	}

	if !normalize.AmountsEqual(result.Totals.Brecha, decimal.Zero, config.ToleranciaMonto()) {
		all = append(all, model.Anomaly{
			Code:       "SALDO_VIVO_ARRastrado",
			Severity:   model.SeverityAlta,
			Message:    fmt.Sprintf("Brecha diaria de %s USD sin explicar", result.Totals.Brecha.StringFixed(2)),
			EntityID:   result.FechaStr,
			EntityType: "run",
		})
	}

	result.Anomalies = append(result.Anomalies, all...)
}

func (d *Detector) checkEvent(ev *model.ChequeEvent, fechaCierre time.Time) []model.Anomaly {
	var out []model.Anomaly
	out = append(out, ev.Anomalies...)

	agencia := ev.Ckscan.Agencia
	expectedLiq := config.ExpectedLiquidacionDate(ev.FechaOp, agencia)
	vencida := config.LiquidacionVencida(ev.FechaOp, fechaCierre, agencia)
	liqDetails := map[string]string{
		"cuenta":            ev.CuentaReceptor,
		"monto":             ev.Monto.StringFixed(2),
		"agencia":           strconv.Itoa(agencia),
		"fecha_efectiva":    normalize.FormatDateYYYYMMDD(ev.FechaOp),
		"fecha_esperada_sicom": normalize.FormatDateYYYYMMDD(expectedLiq),
	}

	if ev.EstadoCK == "S" && ev.Sicom == nil {
		if !vencida {
			ev.Lifecycle = model.LifecyclePendienteLiquidacion
			out = append(out, model.Anomaly{
				Code:       "PENDIENTE_LIQUIDACION",
				Severity:   model.SeverityBaja,
				Message:    fmt.Sprintf("Cheque %d agencia %d: SICOM esperado el %s (aun en ventana)", ev.NumCheque, agencia, normalize.FormatDateYYYYMMDD(expectedLiq)),
				EntityID:   ev.ID,
				EntityType: "cheque",
				Details:    liqDetails,
			})
		} else if ev.TransCargo != nil {
			out = append(out, model.Anomaly{
				Code:       "RECHAZO_MANUAL_SICOM",
				Severity:   model.SeverityAlta,
				Message:    fmt.Sprintf("Cheque %d contabilizado y escaneado sin registro SICOM — requiere rechazo manual", ev.NumCheque),
				EntityID:   ev.ID,
				EntityType: "cheque",
				Details:    liqDetails,
			})
			ev.Lifecycle = model.LifecycleRechazadoManual
		} else {
			out = append(out, model.Anomaly{
				Code:       "CKSCAN_SIN_SICOM",
				Severity:   model.SeverityAlta,
				Message:    fmt.Sprintf("Cheque %d escaneado sin respuesta SICOM (vencio ventana %s)", ev.NumCheque, normalize.FormatDateYYYYMMDD(expectedLiq)),
				EntityID:   ev.ID,
				EntityType: "cheque",
				Details:    liqDetails,
			})
		}
	}

	if ev.EstadoCK == "P" {
		out = append(out, model.Anomaly{
			Code:       "PENDIENTE_ESCANEO",
			Severity:   model.SeverityMedia,
			Message:    fmt.Sprintf("Cheque %d pendiente de escaneo al cierre", ev.NumCheque),
			EntityID:   ev.ID,
			EntityType: "cheque",
		})
	}

	if ev.TransCargo == nil && (ev.EstadoCK == "S" || ev.EstadoCK == "R") {
		out = append(out, model.Anomaly{
			Code:       "CKSCAN_SIN_TRANS",
			Severity:   model.SeverityMedia,
			Message:    fmt.Sprintf("Cheque %d sin cargo contable", ev.NumCheque),
			EntityID:   ev.ID,
			EntityType: "cheque",
		})
	}

	if ev.Sicom != nil && normalize.IsSICOMRechazado(ev.Sicom.Record.Estado) && ev.EstadoCK != "R" {
		out = append(out, model.Anomaly{
			Code:       "RECHAZO_SICOM_SIN_R",
			Severity:   model.SeverityAlta,
			Message:    fmt.Sprintf("SICOM rechazado pero ckscan en estado %s", ev.EstadoCK),
			EntityID:   ev.ID,
			EntityType: "cheque",
		})
	}

	rejected := ev.EstadoCK == "R" ||
		(ev.Sicom != nil && normalize.IsSICOMRechazado(ev.Sicom.Record.Estado)) ||
		ev.Lifecycle == model.LifecycleRechazadoManual
	if rejected && ev.TransRechazo == nil && ev.Lifecycle == model.LifecycleRechazadoManual {
		out = append(out, model.Anomaly{
			Code:       "RECHAZO_MANUAL_SIN_ABONO",
			Severity:   model.SeverityAlta,
			Message:    fmt.Sprintf("Rechazo manual cheque %d pendiente de abono en cuenta rechazos", ev.NumCheque),
			EntityID:   ev.ID,
			EntityType: "cheque",
			Details:    liqDetails,
		})
	} else if rejected && ev.TransRechazo == nil && ev.Lifecycle != model.LifecycleRechazadoManual {
		out = append(out, model.Anomaly{
			Code:       "RECHAZO_SIN_ABONO_TRANS",
			Severity:   model.SeverityAlta,
			Message:    fmt.Sprintf("Rechazo cheque %d sin abono en cuenta rechazos", ev.NumCheque),
			EntityID:   ev.ID,
			EntityType: "cheque",
		})
	}

	if ev.TransCargo != nil && ev.Sicom != nil {
		if !normalize.AmountsEqual(ev.TransCargo.Records[0].Monto, ev.Sicom.Record.Monto, config.ToleranciaMonto()) &&
			ev.TransCargo.Confidence != model.ConfidenceComposite {
			for _, t := range ev.TransCargo.Records {
				if normalize.AmountsEqual(t.Monto, ev.Monto, config.ToleranciaMonto()) {
					goto skipMonto
				}
			}
			out = append(out, model.Anomaly{
				Code:       "MONTO_INCONSISTENTE",
				Severity:   model.SeverityAlta,
				Message:    "Montos inconsistentes entre trans y sicom",
				EntityID:   ev.ID,
				EntityType: "cheque",
			})
		skipMonto:
		}
	}

	if rejected && ev.TransRechazo == nil && ev.TransCargo != nil && ev.Lifecycle != model.LifecycleRechazadoManual {
		ev.Lifecycle = model.LifecycleSaldoVivo
	}

	if len(out) > 0 && ev.Lifecycle != model.LifecycleLiquidado && ev.Lifecycle != model.LifecyclePendienteLiquidacion {
		if ev.Lifecycle != model.LifecycleRechazadoManual {
			ev.Lifecycle = model.LifecycleAnomalia
		}
	}

	ev.Anomalies = out
	return out
}
