package reconcile

import (
	"compensa/internal/config"
	"compensa/internal/model"
	"compensa/internal/normalize"

	"github.com/shopspring/decimal"
)

func ComputeTotals(trans []model.TransRecord, events []model.ChequeEvent, sicom []model.SicomRecord) model.DailyTotals {
	t := model.DailyTotals{}
	reglaComp := config.ReglaCompensacion()
	reglaRech := config.ReglaRechazos()
	cuentaComp := config.CuentaCompensacion()
	cuentaRech := config.CuentaRechazos()

	for _, tr := range trans {
		if config.MatchesRegla(tr, cuentaComp, reglaComp) {
			t.TotalCargosTrans = t.TotalCargosTrans.Add(tr.Monto)
		}
		if config.MatchesRegla(tr, cuentaRech, reglaRech) {
			t.TotalAbonosRechazo = t.TotalAbonosRechazo.Add(tr.Monto)
		}
	}

	for _, ev := range events {
		t.TotalCkscanRegistrado = t.TotalCkscanRegistrado.Add(ev.Monto)
		if ev.EstadoCK == "S" || ev.EstadoCK == "R" {
			t.TotalCkscanEscaneado = t.TotalCkscanEscaneado.Add(ev.Monto)
		}
	}

	for _, s := range sicom {
		if normalize.IsSICOMAceptado(s.Estado) {
			t.TotalSICOMAceptado = t.TotalSICOMAceptado.Add(s.Monto)
		}
		if normalize.IsSICOMRechazado(s.Estado) {
			t.TotalSICOMRechazado = t.TotalSICOMRechazado.Add(s.Monto)
		}
	}

	t.SaldoVivoContable = t.TotalCargosTrans.Sub(t.TotalAbonosRechazo)

	explained := decimal.Zero
	for _, ev := range events {
		if ev.Sicom != nil {
			explained = explained.Add(ev.Monto)
		}
	}
	t.SaldoExplicadoSICOM = explained
	t.Brecha = t.SaldoVivoContable.Sub(t.SaldoExplicadoSICOM)

	return t
}

func DeriveLifecycle(events []model.ChequeEvent) {
	for i := range events {
		ev := &events[i]
		if len(ev.Anomalies) > 0 && ev.Lifecycle != model.LifecycleLiquidado {
			continue
		}
		if ev.Sicom != nil && normalize.IsSICOMAceptado(ev.Sicom.Record.Estado) {
			ev.Lifecycle = model.LifecycleLiquidado
		} else if ev.Sicom != nil && normalize.IsSICOMRechazado(ev.Sicom.Record.Estado) {
			ev.Lifecycle = model.LifecycleRechazadoSICOM
		} else if ev.EstadoCK == "S" {
			ev.Lifecycle = model.LifecycleEscaneado
		} else if ev.EstadoCK == "R" {
			ev.Lifecycle = model.LifecycleRechazadoLocal
		} else if ev.EstadoCK == "P" {
			ev.Lifecycle = model.LifecycleRegistrado
		}
		if ev.TransCargo == nil && (ev.EstadoCK == "S" || ev.EstadoCK == "R") {
			ev.Lifecycle = model.LifecycleSinContabilizar
		}
	}
}
