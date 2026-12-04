package app_test

import (
	"errors"
	"testing"

	"github.com/SergProg08/english_app/core/config"
	"github.com/SergProg08/english_app/core/internal/app"
)

func TestOpenRedis(t *testing.T) {
	t.Parallel()

	//nolint:gosec // Malformed URL fixture verifies that parsing never exposes credentials.
	client, err := app.OpenRedis(t.Context(), &config.Global{RedisURL: "redis://user:secret%zz@host/0"})

	if !errors.Is(err, config.ErrInvalidRedisURL) {
		t.Fatalf("expected a safe configuration error, got %v", err)
	}

	if client != nil {
		t.Fatal("invalid configuration must not allocate resources")
	}
}
