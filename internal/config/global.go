package config

import (
	"fmt"
	"sync"
)

const (
	defaultCuentaCompensacion = "1110030100210506"
	defaultCuentaRechazos     = "1110030200100000"
	defaultToleranciaMonto    = 0.01
)

type ParamStore struct {
	mu   sync.RWMutex
	path string
	p    *Parametros
}

var globalStore *ParamStore

func InitGlobal(path string) error {
	if path == "" {
		path = "./parametros.json"
	}
	p, err := LoadParametros(path)
	if err != nil {
		return err
	}
	globalStore = &ParamStore{path: path, p: p}
	return nil
}

func ReloadGlobal() error {
	if globalStore == nil {
		return fmt.Errorf("parametros globales no inicializados")
	}
	globalStore.mu.Lock()
	defer globalStore.mu.Unlock()
	p, err := LoadParametros(globalStore.path)
	if err != nil {
		return err
	}
	globalStore.p = p
	return nil
}

func Global() *Parametros {
	if globalStore == nil {
		return DefaultParametros()
	}
	globalStore.mu.RLock()
	defer globalStore.mu.RUnlock()
	return globalStore.p
}

func GlobalPath() string {
	if globalStore == nil {
		return "./parametros.json"
	}
	globalStore.mu.RLock()
	defer globalStore.mu.RUnlock()
	return globalStore.path
}

func SaveGlobal(p *Parametros) error {
	if globalStore == nil {
		return fmt.Errorf("parametros globales no inicializados")
	}
	p.Normalize()
	if err := p.Validate(); err != nil {
		return err
	}
	globalStore.mu.Lock()
	defer globalStore.mu.Unlock()
	if err := SaveParametros(globalStore.path, p); err != nil {
		return err
	}
	globalStore.p = p
	return nil
}

func CuentaCompensacion() string {
	return Global().Cuentas.Compensacion
}

func CuentaRechazos() string {
	return Global().Cuentas.Rechazos
}

func ReglaCompensacion() ReglaTrans {
	return Global().ReglasTrans.Compensacion
}

func ReglaRechazos() ReglaTrans {
	return Global().ReglasTrans.Rechazos
}

func ToleranciaMonto() float64 {
	return Global().ToleranciaMonto
}
