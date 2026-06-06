package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	ServerPort              int    `yaml:"server_port"`
	VentanaReintentoDias    int    `yaml:"ventana_reintento_dias"`
	VentanaRiesgoFraudeDias int   `yaml:"ventana_riesgo_fraude_dias"`
	BICMap                  string `yaml:"bic_map"`
	DB                      string `yaml:"db"`
	ParametrosPath          string `yaml:"parametros"`
}

func (c *Config) DefaultServerPort() int {
	if c.ServerPort > 0 {
		return c.ServerPort
	}
	return 8080
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if cfg.VentanaReintentoDias == 0 {
		cfg.VentanaReintentoDias = 3
	}
	if cfg.VentanaRiesgoFraudeDias == 0 {
		cfg.VentanaRiesgoFraudeDias = 2
	}
	if cfg.DB == "" {
		cfg.DB = "./compensa.db"
	}
	if cfg.ParametrosPath == "" {
		cfg.ParametrosPath = "./parametros.json"
	}
	return &cfg, nil
}
