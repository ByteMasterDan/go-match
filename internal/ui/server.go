package ui

import (
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"time"

	"compensa/internal/config"
	"compensa/internal/ledger"
)

var serverLog = log.New(os.Stdout, "", log.LstdFlags)

type responseLogger struct {
	http.ResponseWriter
	status int
}

func (w *responseLogger) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rl := &responseLogger{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rl, r)
		serverLog.Printf("%s %s %d (%s)", r.Method, r.URL.Path, rl.status, time.Since(start).Round(time.Millisecond))
	})
}

type Server struct {
	cfg   *config.Config
	store *ledger.Store
	mux   *http.ServeMux
}

func NewServer(cfg *config.Config, store *ledger.Store) (*Server, error) {
	s := &Server{cfg: cfg, store: store, mux: http.NewServeMux()}
	if err := s.routes(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Server) routes() error {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		return err
	}
	fileServer := http.FileServer(http.FS(sub))

	s.mux.HandleFunc("GET /api/runs", s.handleListRuns)
	s.mux.HandleFunc("GET /api/runs/{id}", s.handleGetRun)
	s.mux.HandleFunc("GET /api/runs/{id}/anomalies", s.handleRunAnomalies)
	s.mux.HandleFunc("GET /api/runs/{id}/events", s.handleRunEvents)
	s.mux.HandleFunc("GET /api/runs/{id}/events/{eventId}", s.handleEventDetail)
	s.mux.HandleFunc("GET /api/open-items", s.handleOpenItems)
	s.mux.HandleFunc("POST /api/open-items/{id}/resolve", s.handleResolveItem)
	s.mux.HandleFunc("POST /api/reconcile", s.handleReconcile)
	s.mux.HandleFunc("GET /api/config", s.handleConfig)
	s.mux.HandleFunc("GET /api/parametros", s.handleGetParametros)
	s.mux.HandleFunc("GET /api/parametros/defaults", s.handleGetParametrosDefaults)
	s.mux.HandleFunc("PUT /api/parametros", s.handlePutParametros)
	s.mux.HandleFunc("GET /api/data/records", s.handleQueryStoredRecords)
	s.mux.HandleFunc("GET /api/data/days", s.handleListDataDays)
	s.mux.HandleFunc("GET /api/data/days/{fecha}", s.handleGetDataDay)
	s.mux.HandleFunc("DELETE /api/data/days", s.handleDeleteDataDays)
	s.mux.HandleFunc("DELETE /api/data/days/{fecha}", s.handleDeleteDataDay)
	s.mux.HandleFunc("POST /api/data/days/delete", s.handleDeleteSelectedDays)
	s.mux.HandleFunc("DELETE /api/data/staging", s.handleDeleteAllStaging)
	s.mux.HandleFunc("POST /api/data/import", s.handleImportData)
	s.mux.HandleFunc("POST /api/reconcile/from-db/range", s.handleReconcileRangeFromDB)
	s.mux.HandleFunc("POST /api/reconcile/from-db", s.handleReconcileFromDB)
	s.mux.Handle("/", fileServer)
	return nil
}

func (s *Server) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		s.mux.ServeHTTP(w, r)
	})
}

func Run(cfg *config.Config, port int, openBrowser bool) error {
	if !tryAcquireInstanceLock() {
		time.Sleep(500 * time.Millisecond)
		if _, ok := probeExistingPorts(port, openBrowser); ok {
			return nil
		}
		return fmt.Errorf("otra instancia de Compensa esta iniciando; intente de nuevo en unos segundos")
	}
	defer releaseInstanceLock()

	store, err := ledger.Open(cfg.DB)
	if err != nil {
		return err
	}
	defer store.Close()

	srv, err := NewServer(cfg, store)
	if err != nil {
		return err
	}

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	url := formatServerURL(port)

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if isCompensaHealthy(port) {
			focusExistingInstance(port, openBrowser)
			return nil
		}
		return portInUseError(port, err)
	}
	defer ln.Close()

	if err := writeRuntime(port); err != nil {
		serverLog.Printf("aviso: no se pudo escribir runtime: %v", err)
	}
	defer removeRuntime()

	httpSrv := &http.Server{
		Handler:           loggingMiddleware(srv.handler()),
		ReadHeaderTimeout: 10 * time.Second,
	}

	fmt.Println("========================================")
	fmt.Println("  COMPENSA - Servidor en ejecucion")
	fmt.Println("========================================")
	fmt.Printf("  Estado:  ACTIVO\n")
	fmt.Printf("  URL:     %s\n", url)
	fmt.Printf("  Puerto:  %d\n", port)
	fmt.Printf("  DB:      %s\n", cfg.DB)
	fmt.Printf("  Config:  %s\n", cfg.ParametrosPath)
	fmt.Println("----------------------------------------")
	if openBrowser {
		fmt.Println("  Abriendo navegador...")
		go openURL(url)
	} else {
		fmt.Println("  Abra la URL en su navegador.")
	}
	fmt.Println("  Logs de actividad (Ctrl+C para detener):")
	fmt.Println("----------------------------------------")

	return httpSrv.Serve(ln)
}

func openURL(url string) {
	time.Sleep(300 * time.Millisecond)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
