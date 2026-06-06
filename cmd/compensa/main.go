package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"compensa/internal/config"
	"compensa/internal/ledger"
	"compensa/internal/report"
	"compensa/internal/service"
	"compensa/internal/ui"
)

func main() {
	if len(os.Args) < 2 {
		chdirToExecutable()
		runServe([]string{"--open"})
		return
	}

	switch os.Args[1] {
	case "reconcile":
		runReconcile(os.Args[2:])
	case "report":
		runReport(os.Args[2:])
	case "ledger":
		runLedger(os.Args[2:])
	case "serve":
		runServe(os.Args[2:])
	case "import":
		runImport(os.Args[2:])
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "comando desconocido: %s\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`Compensa - Maquina forense de conciliacion de cheques

Uso:
  compensa                          inicia la UI web (puerto 8080, abre navegador)
  compensa serve [--port 8080] [--config FILE] [--open]
  compensa reconcile --date YYYYMMDD --trans FILE --ckscan FILE --sicom FILE [--config FILE] [--out DIR]
  compensa reconcile --from-db --from YYYYMMDD --to YYYYMMDD [--config FILE] [--out DIR]
  compensa import --date YYYYMMDD [--trans FILE] [--ckscan FILE] [--sicom FILE] [--nota TEXT] [--config FILE]
  compensa report [--run-id latest|YYYYMMDD|ID] [--format console|json|csv] [--out DIR] [--config FILE]
  compensa ledger open [--since YYYYMMDD] [--config FILE]
  compensa ledger resolve --id ID --nota "texto" [--config FILE]`)
}

func chdirToExecutable() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = os.Chdir(filepath.Dir(exe))
}

func pauseBeforeExit() {
	if runtime.GOOS != "windows" {
		return
	}
	fmt.Print("\nPresione Enter para cerrar...")
	_, _ = bufio.NewReader(os.Stdin).ReadBytes('\n')
}

func loadConfig(path string) *config.Config {
	cfg, err := config.LoadWithParametros(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error cargando config: %v\n", err)
		os.Exit(1)
	}
	return cfg
}

func runReconcile(args []string) {
	fs := flag.NewFlagSet("reconcile", flag.ExitOnError)
	date := fs.String("date", "", "fecha operativa YYYYMMDD")
	from := fs.String("from", "", "inicio rango YYYYMMDD (con --from-db)")
	to := fs.String("to", "", "fin rango YYYYMMDD (con --from-db)")
	fromDB := fs.Bool("from-db", false, "conciliar rango fusionado desde almacen SQLite")
	transFile := fs.String("trans", "", "archivo trans CSV")
	ckscanFile := fs.String("ckscan", "", "archivo ckscan CSV")
	sicomFile := fs.String("sicom", "", "archivo sicom CSV")
	configFile := fs.String("config", "config.yaml", "archivo de configuracion")
	outDir := fs.String("out", "./reportes", "directorio de salida")
	_ = fs.Parse(args)

	cfg := loadConfig(*configFile)
	store, err := ledger.Open(cfg.DB)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error abriendo DB: %v\n", err)
		os.Exit(1)
	}
	defer store.Close()

	if *fromDB {
		if *from == "" || *to == "" {
			fmt.Fprintln(os.Stderr, "reconcile --from-db requiere --from y --to")
			os.Exit(1)
		}
		out, err := service.ReconcileRangeFromStore(cfg, *from, *to, store)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		run, err := store.GetRunByID(out.RunID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error leyendo run: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(out.Message)
		fmt.Printf("Run ID: %d | Dias: %v | Omitidos: %v\n", out.RunID, out.DaysIncluded, out.DaysSkipped)
		fmt.Printf("Filas: trans=%d ckscan=%d sicom=%d\n", out.TransRows, out.CkscanRows, out.SicomRows)
		if run != nil {
			fmt.Printf("Anomalias: %d\n", run.AnomalyCount)
		}
		return
	}

	if *date == "" || *transFile == "" || *ckscanFile == "" || *sicomFile == "" {
		fmt.Fprintln(os.Stderr, "reconcile requiere --date, --trans, --ckscan, --sicom (o --from-db --from --to)")
		os.Exit(1)
	}

	out, err := service.Reconcile(cfg, service.ReconcileInput{
		Date:       *date,
		TransPath:  *transFile,
		CkscanPath: *ckscanFile,
		SicomPath:  *sicomFile,
	}, store)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	report.PrintConsole(out.Result)
	if err := service.WriteReports(out.Result, *outDir); err != nil {
		fmt.Fprintf(os.Stderr, "error reportes: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("\nReportes guardados en %s\n", *outDir)
}

func runImport(args []string) {
	fs := flag.NewFlagSet("import", flag.ExitOnError)
	date := fs.String("date", "", "fecha operativa YYYYMMDD")
	transFile := fs.String("trans", "", "archivo trans CSV")
	ckscanFile := fs.String("ckscan", "", "archivo ckscan CSV")
	sicomFile := fs.String("sicom", "", "archivo sicom CSV")
	nota := fs.String("nota", "", "nota opcional")
	configFile := fs.String("config", "config.yaml", "config")
	_ = fs.Parse(args)

	if *date == "" {
		fmt.Fprintln(os.Stderr, "import requiere --date")
		os.Exit(1)
	}
	if *transFile == "" && *ckscanFile == "" && *sicomFile == "" {
		fmt.Fprintln(os.Stderr, "indique al menos --trans, --ckscan o --sicom")
		os.Exit(1)
	}

	cfg := loadConfig(*configFile)
	store, err := ledger.Open(cfg.DB)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error DB: %v\n", err)
		os.Exit(1)
	}
	defer store.Close()

	results, err := service.ImportFromPaths(cfg, store, *date, *nota, *transFile, *ckscanFile, *sicomFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	for _, r := range results {
		fmt.Printf("  %s: %d filas (%s)\n", r.Source, r.Rows, r.Filename)
	}
	day, _ := store.GetOperationalDay(*date)
	if day != nil {
		fmt.Printf("\nDia %s — completo: %v (trans=%d ckscan=%d sicom=%d)\n",
			*date, day.Complete, day.TransRows, day.CkscanRows, day.SicomRows)
	}
}

func runServe(args []string) {
	chdirToExecutable()

	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	configFile := fs.String("config", "config.yaml", "archivo de configuracion")
	port := fs.Int("port", 0, "puerto HTTP (0 = usar server_port de config.yaml)")
	openBrowser := fs.Bool("open", true, "abrir navegador al iniciar")
	_ = fs.Parse(args)

	cfg := loadConfig(*configFile)
	serverPort := *port
	if serverPort == 0 {
		serverPort = cfg.DefaultServerPort()
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sig
		fmt.Println("\nDeteniendo servidor...")
		os.Exit(0)
	}()

	if ui.TryReuseExisting(serverPort, *openBrowser) {
		return
	}

	if err := ui.Run(cfg, serverPort, *openBrowser); err != nil {
		fmt.Fprintf(os.Stderr, "error servidor: %v\n", err)
		if len(os.Args) < 2 {
			pauseBeforeExit()
		}
		os.Exit(1)
	}
}

func runReport(args []string) {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	runSpec := fs.String("run-id", "latest", "run ID, latest, o fecha YYYYMMDD")
	format := fs.String("format", "console", "console, json, csv")
	outDir := fs.String("out", "./reportes", "directorio de salida")
	configFile := fs.String("config", "config.yaml", "archivo de configuracion")
	_ = fs.Parse(args)

	cfg := loadConfig(*configFile)
	store, err := ledger.Open(cfg.DB)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error abriendo DB: %v\n", err)
		os.Exit(1)
	}
	defer store.Close()

	runID, err := store.RunIDBySpec(*runSpec)
	if err != nil {
		fmt.Fprintf(os.Stderr, "run no encontrado: %v\n", err)
		os.Exit(1)
	}

	anomalies, err := store.AnomaliesByRun(runID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error leyendo anomalias: %v\n", err)
		os.Exit(1)
	}

	sum, _ := store.LatestRun()
	fmt.Printf("Reporte run ID %d\n", runID)
	if sum != nil {
		fmt.Printf("Fecha: %s | Brecha: %s | Anomalias: %d\n\n", sum.FechaStr, sum.Brecha.StringFixed(2), len(anomalies))
	}

	switch *format {
	case "csv":
		path := filepath.Join(*outDir, fmt.Sprintf("anomalias_run_%d.csv", runID))
		if err := report.WriteAnomaliesCSV(anomalies, path); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("CSV exportado: %s\n", path)
	case "json":
		path := filepath.Join(*outDir, fmt.Sprintf("anomalias_run_%d.json", runID))
		data, err := json.MarshalIndent(anomalies, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		if err := os.WriteFile(path, data, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("JSON exportado: %s\n", path)
	default:
		for _, a := range anomalies {
			fmt.Printf("  [%s] %s: %s (%s)\n", a.Severity, a.Code, a.Message, a.EntityID)
		}
	}
}

func runLedger(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "ledger requiere subcomando: open | resolve")
		os.Exit(1)
	}

	switch args[0] {
	case "open":
		fs := flag.NewFlagSet("ledger open", flag.ExitOnError)
		since := fs.String("since", "", "fecha minima YYYYMMDD")
		configFile := fs.String("config", "config.yaml", "config")
		_ = fs.Parse(args[1:])

		cfg := loadConfig(*configFile)
		store, err := ledger.Open(cfg.DB)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error DB: %v\n", err)
			os.Exit(1)
		}
		defer store.Close()

		items, err := store.ListOpenItems(*since)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Saldos abiertos: %d\n\n", len(items))
		for _, it := range items {
			fmt.Printf("  ID=%d [%s] %s | %s | %s USD | %s\n",
				it.ID, it.Codigo, it.EntityType, it.EntityID,
				it.Monto.StringFixed(2), it.Descripcion)
		}

	case "resolve":
		fs := flag.NewFlagSet("ledger resolve", flag.ExitOnError)
		id := fs.Int64("id", 0, "ID del open item")
		nota := fs.String("nota", "", "nota de auditoria")
		configFile := fs.String("config", "config.yaml", "config")
		_ = fs.Parse(args[1:])

		if *id == 0 || *nota == "" {
			fmt.Fprintln(os.Stderr, "resolve requiere --id y --nota")
			os.Exit(1)
		}
		cfg := loadConfig(*configFile)
		store, err := ledger.Open(cfg.DB)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error DB: %v\n", err)
			os.Exit(1)
		}
		defer store.Close()
		if err := store.ResolveItem(*id, *nota); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Item %d marcado como resuelto.\n", *id)

	default:
		fmt.Fprintf(os.Stderr, "subcomando ledger desconocido: %s\n", args[0])
		os.Exit(1)
	}
}
