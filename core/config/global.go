package config

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Global struct {
	Mode              string        `yaml:"mode"`
	HTTPAddress       string        `yaml:"http_address"`
	ReadHeaderTimeout time.Duration `yaml:"read_header_timeout"`
	RequestTimeout    time.Duration `yaml:"request_timeout"`
	ShutdownTimeout   time.Duration `yaml:"shutdown_timeout"`
	LogLevel          slog.Level    `yaml:"log_level"`
	DatabaseURL       string        `yaml:"-"`
	RedisURL          string        `yaml:"-"`
}

func Load(path string) (*Global, error) {
	file, err := os.Open(path) //nolint:gosec // The configuration path is operator-supplied, never HTTP input.
	if err != nil {
		return nil, fmt.Errorf("open configuration: %w", err)
	}
	defer func() { _ = file.Close() }()

	var cfg Global

	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)

	if err := decoder.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("decode configuration: %w", err)
	}

	cfg.DatabaseURL = os.Getenv("DATABASE_URL")

	cfg.RedisURL = os.Getenv("REDIS_URL")
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate configuration: %w", err)
	}

	return &cfg, nil
}

func (cfg *Global) Validate() error {
	if cfg.Mode != "local" {
		return fmt.Errorf("%w: %q", ErrUnsupportedMode, cfg.Mode)
	}

	if err := validateAddress(cfg.HTTPAddress); err != nil {
		return err
	}

	if cfg.ReadHeaderTimeout <= 0 || cfg.RequestTimeout <= 0 || cfg.ShutdownTimeout <= 0 {
		return ErrInvalidTimeout
	}

	if strings.TrimSpace(cfg.DatabaseURL) == "" || strings.TrimSpace(cfg.RedisURL) == "" {
		return ErrMissingConnections
	}

	return nil
}

func validateAddress(address string) error {
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("parse listener address: %w", err)
	}

	number, err := strconv.Atoi(port)
	if err != nil {
		return fmt.Errorf("parse listener port: %w", err)
	}

	if number <= 0 || number > 65535 {
		return ErrInvalidPort
	}

	return nil
}
