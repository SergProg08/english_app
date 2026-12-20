package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/SergProg08/english_app/core/config"
)

func TestGlobal_Validate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		change    func(*config.Global)
		wantError bool
	}{
		{name: "success_local", change: func(*config.Global) {}},
		{
			name:      "fail_production_not_implemented",
			change:    func(cfg *config.Global) { cfg.Mode = "production" },
			wantError: true,
		},
		{name: "fail_missing_database", change: func(cfg *config.Global) { cfg.DatabaseURL = "" }, wantError: true},
		{name: "fail_missing_redis", change: func(cfg *config.Global) { cfg.RedisURL = " " }, wantError: true},
		{name: "fail_timeout", change: func(cfg *config.Global) { cfg.HTTP.RequestTimeout = 0 }, wantError: true},
		{name: "fail_address", change: func(cfg *config.Global) { cfg.HTTP.Address = "8080" }, wantError: true},
		{name: "fail_zero_port", change: func(cfg *config.Global) { cfg.HTTP.Address = ":0" }, wantError: true},
		{name: "fail_port_out_of_range", change: func(cfg *config.Global) { cfg.HTTP.Address = ":65536" }, wantError: true},
		{name: "fail_non_numeric_port", change: func(cfg *config.Global) { cfg.HTTP.Address = ":http" }, wantError: true},
		{name: "fail_missing_smtp", change: func(cfg *config.Global) { cfg.SMTP.Address = "" }, wantError: true},
		{name: "fail_auth_ttl", change: func(cfg *config.Global) { cfg.Auth.CodeTTL = 0 }, wantError: true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := validConfig()
			tt.change(cfg)

			if err := cfg.Validate(); (err != nil) != tt.wantError {
				t.Fatalf("Validate() error = %v, wantError %v", err, tt.wantError)
			}
		})
	}
}

// Environment is process-wide; t.Setenv prevents parallel execution.
func TestGlobal_Load(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://local/db")
	t.Setenv("REDIS_URL", "redis://local/0")
	t.Setenv("AUTH_CODE_SECRET", "local-test-secret")
	path := filepath.Join(t.TempDir(), "local.yaml")

	content := `mode: local
log_level: INFO
http:
  address: ':8080'
  read_header_timeout: 5s
  request_timeout: 5s
  shutdown_timeout: 10s
smtp:
  address: 'mailpit:1025'
  from: 'noreply@localhost'
auth:
  code_ttl: 10m
  session_ttl: 720h
  session_refresh: 24h
  cookie_secure: false
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.DatabaseURL != "postgres://local/db" || cfg.HTTP.RequestTimeout != 5*time.Second {
		t.Fatalf("unexpected configuration: mode %q, timeout %v", cfg.Mode, cfg.HTTP.RequestTimeout)
	}

	if _, err := config.Load(path + ".missing"); err == nil {
		t.Fatal("missing file must be rejected")
	}

	if err := os.WriteFile(path, []byte(content+"typo: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := config.Load(path); err == nil {
		t.Fatal("unknown YAML field must be rejected")
	}
}

func validConfig() *config.Global {
	return &config.Global{
		Mode: "local",
		HTTP: config.HTTP{
			Address:           ":8080",
			ReadHeaderTimeout: time.Second,
			RequestTimeout:    time.Second,
			ShutdownTimeout:   time.Second,
		},
		SMTP: config.SMTP{
			Address: "mailpit:1025",
			From:    "noreply@localhost",
		},
		Auth: config.Auth{
			CodeTTL:        time.Minute,
			SessionTTL:     time.Hour,
			SessionRefresh: time.Minute,
		},
		DatabaseURL: "postgres://local/db",
		RedisURL:    "redis://local/0",
	}
}
