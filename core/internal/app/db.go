package app

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/SergProg08/english_app/core/config"
)

func OpenPostgres(ctx context.Context, cfg *config.Global) (*pgxpool.Pool, error) {
	settings, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	// Parsing errors can contain credentials; expose only a safe sentinel.
	if err != nil {
		return nil, config.ErrInvalidDatabaseURL
	}

	settings.MaxConns = 10
	settings.ConnConfig.ConnectTimeout = cfg.HTTP.RequestTimeout

	pool, err := pgxpool.NewWithConfig(ctx, settings)
	if err != nil {
		return nil, fmt.Errorf("create postgres pool: %w", err)
	}

	checkCtx, cancel := context.WithTimeout(ctx, cfg.HTTP.RequestTimeout)
	defer cancel()

	if err := pool.Ping(checkCtx); err != nil {
		pool.Close()

		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	return pool, nil
}
