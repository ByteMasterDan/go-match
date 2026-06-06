package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const healthProbeTimeout = 800 * time.Millisecond

func isCompensaHealthy(port int) bool {
	client := &http.Client{Timeout: healthProbeTimeout}
	resp, err := client.Get(formatServerURL(port) + "/api/config")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var body map[string]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return false
	}
	_, ok := body["cuentas"]
	return ok
}

func focusExistingInstance(port int, openBrowser bool) {
	url := formatServerURL(port)
	fmt.Println("========================================")
	fmt.Println("  COMPENSA - Instancia existente")
	fmt.Println("========================================")
	fmt.Printf("  URL:     %s\n", url)
	fmt.Println("  El servidor ya estaba en ejecucion.")
	if openBrowser {
		fmt.Println("  Abriendo navegador...")
		go openURL(url)
	} else {
		fmt.Println("  Abra la URL en su navegador.")
	}
	fmt.Println("========================================")
}

func probeExistingPorts(configuredPort int, openBrowser bool) (int, bool) {
	cleanupStaleRuntime()
	for _, port := range portsToProbe(configuredPort) {
		if isCompensaHealthy(port) {
			focusExistingInstance(port, openBrowser)
			return port, true
		}
	}
	return 0, false
}

// TryReuseExisting detecta un servidor Compensa activo y reabre el navegador.
// Retorna true si no debe iniciarse una nueva instancia.
func TryReuseExisting(configuredPort int, openBrowser bool) bool {
	if _, ok := probeExistingPorts(configuredPort, openBrowser); ok {
		return true
	}
	if tryAcquireInstanceLock() {
		releaseInstanceLock()
		return false
	}

	for i := 0; i < 4; i++ {
		time.Sleep(500 * time.Millisecond)
		if _, ok := probeExistingPorts(configuredPort, openBrowser); ok {
			return true
		}
	}
	return false
}

func portInUseError(port int, listenErr error) error {
	if isCompensaHealthy(port) {
		return nil
	}
	msg := fmt.Sprintf(`puerto %d ocupado por otra aplicacion (no es Compensa).
Cierre esa aplicacion o cambie server_port en config.yaml / use: compensa serve --port %d

Para ver que proceso usa el puerto (Windows):
  netstat -ano | findstr :%d`, port, port+1, port)
	if listenErr != nil {
		return fmt.Errorf("%s\n\nDetalle: %w", msg, listenErr)
	}
	return errors.New(msg)
}
