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
	Mode           string     `yaml:"mode"`
	LogLevel       slog.Level `yaml:"log_level"`
	HTTP           HTTP       `yaml:"http"`
	SMTP           SMTP       `yaml:"smtp"`
	Auth           Auth       `yaml:"auth"`
	DatabaseURL    string     `yaml:"-"`
	RedisURL       string     `yaml:"-"`
	AuthCodeSecret string     `yaml:"-"`
}

type HTTP struct {
	Address           string        `yaml:"address"`
	ReadHeaderTimeout time.Duration `yaml:"read_header_timeout"`
	RequestTimeout    time.Duration `yaml:"request_timeout"`
	ShutdownTimeout   time.Duration `yaml:"shutdown_timeout"`
}

type SMTP struct {
	Address string `yaml:"address"`
	From    string `yaml:"from"`
}

type Auth struct {
	CodeTTL        time.Duration `yaml:"code_ttl"`
	SessionTTL     time.Duration `yaml:"session_ttl"`
	SessionRefresh time.Duration `yaml:"session_refresh"`
	CookieSecure   bool          `yaml:"cookie_secure"`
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
	cfg.AuthCodeSecret = os.Getenv("AUTH_CODE_SECRET")
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate configuration: %w", err)
	}

	return &cfg, nil
}

func (cfg *Global) Validate() error {
	if cfg.Mode != "local" {
		return fmt.Errorf("%w: %q", ErrUnsupportedMode, cfg.Mode)
	}

	if err := validateAddress(cfg.HTTP.Address); err != nil {
		return err
	}

	if cfg.HTTP.ReadHeaderTimeout <= 0 || cfg.HTTP.RequestTimeout <= 0 || cfg.HTTP.ShutdownTimeout <= 0 {
		return ErrInvalidTimeout
	}

	if strings.TrimSpace(cfg.DatabaseURL) == "" || strings.TrimSpace(cfg.RedisURL) == "" {
		return ErrMissingConnections
	}

	if err := validateAddress(cfg.SMTP.Address); err != nil {
		return ErrInvalidMail
	}

	if strings.TrimSpace(cfg.SMTP.From) == "" {
		return ErrInvalidMail
	}

	if cfg.Auth.CodeTTL <= 0 || cfg.Auth.SessionTTL <= 0 || cfg.Auth.SessionRefresh <= 0 {
		return ErrInvalidAuthTTL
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
