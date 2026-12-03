//go:build integration

package test_test

import (
	"context"
	"testing"
	"time"

	"github.com/SergProg08/english_app/core/config"
	"github.com/SergProg08/english_app/core/internal/app"
)

func TestInfrastructure_Connect(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load("../../deployments/local.yaml")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	database, err := app.OpenPostgres(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	cache, err := app.OpenRedis(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cache.Close() }()

	var version int64

	const query = "SELECT version_id FROM goose_db_version WHERE is_applied ORDER BY id DESC LIMIT 1"
	if err := database.QueryRow(ctx, query).Scan(&version); err != nil {
		t.Fatal(err)
	}

	if version == 0 {
		t.Fatal("bootstrap migration must be applied before startup")
	}

	if err := cache.Ping(ctx).Err(); err != nil {
		t.Fatal(err)
	}
}
