package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type RuntimeState struct {
	Port      int       `json:"port"`
	PID       int       `json:"pid"`
	StartedAt time.Time `json:"started_at"`
}

func runtimeFilePath() string {
	exe, err := os.Executable()
	if err != nil {
		return "compensa.runtime.json"
	}
	return filepath.Join(filepath.Dir(exe), "compensa.runtime.json")
}

func readRuntime() (*RuntimeState, error) {
	data, err := os.ReadFile(runtimeFilePath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var state RuntimeState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	return &state, nil
}

func writeRuntime(port int) error {
	state := RuntimeState{
		Port:      port,
		PID:       os.Getpid(),
		StartedAt: time.Now().UTC(),
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(runtimeFilePath(), data, 0644)
}

func removeRuntime() {
	_ = os.Remove(runtimeFilePath())
}

func cleanupStaleRuntime() {
	state, err := readRuntime()
	if err != nil || state == nil {
		if err != nil {
			removeRuntime()
		}
		return
	}
	if !processAlive(state.PID) {
		removeRuntime()
	}
}

func portsToProbe(configured int) []int {
	seen := make(map[int]bool)
	var out []int
	add := func(p int) {
		if p <= 0 || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	add(configured)
	if state, _ := readRuntime(); state != nil {
		add(state.Port)
	}
	return out
}

func formatServerURL(port int) string {
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}
