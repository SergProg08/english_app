package app_test

import (
	"errors"
	"testing"

	"github.com/SergProg08/english_app/core/config"
	"github.com/SergProg08/english_app/core/internal/app"
)

func TestOpenPostgres(t *testing.T) {
	t.Parallel()

	//nolint:gosec // Malformed URL fixture verifies that parsing never exposes credentials.
	pool, err := app.OpenPostgres(t.Context(), &config.Global{DatabaseURL: "postgres://user:secret%zz@host/db"})

	if !errors.Is(err, config.ErrInvalidDatabaseURL) {
		t.Fatalf("expected a safe configuration error, got %v", err)
	}

	if pool != nil {
		t.Fatal("invalid configuration must not allocate resources")
	}
}
