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
		{name: "fail_timeout", change: func(cfg *config.Global) { cfg.RequestTimeout = 0 }, wantError: true},
		{name: "fail_address", change: func(cfg *config.Global) { cfg.HTTPAddress = "8080" }, wantError: true},
		{name: "fail_zero_port", change: func(cfg *config.Global) { cfg.HTTPAddress = ":0" }, wantError: true},
		{name: "fail_port_out_of_range", change: func(cfg *config.Global) { cfg.HTTPAddress = ":65536" }, wantError: true},
		{name: "fail_non_numeric_port", change: func(cfg *config.Global) { cfg.HTTPAddress = ":http" }, wantError: true},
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
	path := filepath.Join(t.TempDir(), "local.yaml")

	content := `mode: local
http_address: ':8080'
read_header_timeout: 5s
request_timeout: 5s
shutdown_timeout: 10s
log_level: INFO
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.DatabaseURL != "postgres://local/db" || cfg.RequestTimeout != 5*time.Second {
		t.Fatalf("unexpected configuration: mode %q, timeout %v", cfg.Mode, cfg.RequestTimeout)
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
		Mode:              "local",
		HTTPAddress:       ":8080",
		ReadHeaderTimeout: time.Second,
		RequestTimeout:    time.Second,
		ShutdownTimeout:   time.Second,
		DatabaseURL:       "postgres://local/db",
		RedisURL:          "redis://local/0",
	}
}
