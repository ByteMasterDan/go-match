package report

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"compensa/internal/model"
)

func PrintConsole(result *model.ReconcileResult) {
	fmt.Println("=== COMPENSA - Conciliacion EOD ===")
	fmt.Printf("Fecha operativa: %s\n", result.FechaStr)
	fmt.Printf("Run ID:          %d\n\n", result.RunID)

	fmt.Println("--- Cuadre diario ---")
	t := result.Totals
	fmt.Printf("  Cargos trans (cheques):     %12s\n", t.TotalCargosTrans.StringFixed(2))
	fmt.Printf("  Abonos rechazo trans:       %12s\n", t.TotalAbonosRechazo.StringFixed(2))
	fmt.Printf("  Saldo vivo contable:          %12s\n", t.SaldoVivoContable.StringFixed(2))
	fmt.Printf("  Total ckscan registrado:      %12s\n", t.TotalCkscanRegistrado.StringFixed(2))
	fmt.Printf("  Total ckscan escaneado:       %12s\n", t.TotalCkscanEscaneado.StringFixed(2))
	fmt.Printf("  SICOM aceptado:               %12s\n", t.TotalSICOMAceptado.StringFixed(2))
	fmt.Printf("  SICOM rechazado:              %12s\n", t.TotalSICOMRechazado.StringFixed(2))
	fmt.Printf("  Saldo explicado SICOM:        %12s\n", t.SaldoExplicadoSICOM.StringFixed(2))
	fmt.Printf("  BRECHA:                       %12s\n\n", t.Brecha.StringFixed(2))

	fmt.Printf("Cheques procesados: %d\n", len(result.Events))
	fmt.Printf("SICOM huerfanos:    %d\n", len(result.OrphanSicom))
	fmt.Printf("Trans huerfanos:    %d\n", len(result.OrphanTrans))
	fmt.Printf("Anomalias:          %d\n\n", len(result.Anomalies))

	if len(result.Anomalies) > 0 {
		fmt.Println("--- Anomalias ---")
		for _, a := range result.Anomalies {
			fmt.Printf("  [%s] %s: %s (entity=%s)\n", a.Severity, a.Code, a.Message, a.EntityID)
		}
	}
}

func WriteJSON(result *model.ReconcileResult, outPath string) error {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, data, 0644)
}

func WriteAnomaliesCSV(anomalies []model.Anomaly, outPath string) error {
	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil && !os.IsExist(err) {
		return err
	}
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	_ = w.Write([]string{"code", "severity", "message", "entity_id", "entity_type", "details"})
	for _, a := range anomalies {
		details := ""
		if a.Details != nil {
			parts := make([]string, 0, len(a.Details))
			for k, v := range a.Details {
				parts = append(parts, k+"="+v)
			}
			details = strings.Join(parts, "; ")
		}
		_ = w.Write([]string{a.Code, string(a.Severity), a.Message, a.EntityID, a.EntityType, details})
	}
	w.Flush()
	return w.Error()
}

func WriteEventsCSV(events []model.ChequeEvent, outPath string) error {
	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil && !os.IsExist(err) {
		return err
	}
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	_ = w.Write([]string{"id", "cuenta", "cheque", "monto", "estado_ck", "lifecycle", "niu", "sicom", "trans_cargo", "trans_rechazo", "anomalias"})
	for _, ev := range events {
		sicom := ""
		if ev.Sicom != nil {
			sicom = ev.Sicom.Record.Estado
		}
		cargo := ""
		if ev.TransCargo != nil {
			cargo = string(ev.TransCargo.Confidence)
		}
		rechazo := ""
		if ev.TransRechazo != nil {
			rechazo = "yes"
		}
		_ = w.Write([]string{
			ev.ID, ev.CuentaReceptor,
			fmt.Sprintf("%d", ev.NumCheque),
			ev.Monto.StringFixed(2),
			ev.EstadoCK, string(ev.Lifecycle),
			fmt.Sprintf("%d", ev.NIU),
			sicom, cargo, rechazo,
			fmt.Sprintf("%d", len(ev.Anomalies)),
		})
	}
	w.Flush()
	return w.Error()
}
