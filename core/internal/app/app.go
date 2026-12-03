package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/SergProg08/english_app/core/config"
)

type App struct {
	http            *HTTPServer
	probe           *Health
	postgres        *pgxpool.Pool
	redis           *redis.Client
	logger          *slog.Logger
	shutdownTimeout time.Duration
}

// New closes initialized resources on failure; after success Run owns their cleanup.
func New(ctx context.Context, cfg *config.Global) (*App, error) {
	postgres, err := OpenPostgres(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("initialize postgres: %w", err)
	}

	cache, err := OpenRedis(ctx, cfg)
	if err != nil {
		postgres.Close()

		return nil, fmt.Errorf("initialize redis: %w", err)
	}

	logger := NewLogger(cfg)
	probe := NewHealth(cfg.RequestTimeout, map[string]func(context.Context) error{
		"postgres": postgres.Ping,
		"redis": func(ctx context.Context) error {
			if err := cache.Ping(ctx).Err(); err != nil {
				return fmt.Errorf("ping redis: %w", err)
			}

			return nil
		},
	}, logger)

	return &App{
		http:  NewHTTPServer(cfg.HTTPAddress, probe.Handler(), cfg),
		probe: probe, postgres: postgres, redis: cache, logger: logger,
		shutdownTimeout: cfg.ShutdownTimeout,
	}, nil
}

func (application *App) Run(ctx context.Context) error {
	application.probe.ready.Store(true)
	application.logger.InfoContext(ctx, "core started", "mode", "local")

	served := make(chan error, 1)
	go func() { served <- application.http.Run() }()

	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-served:
		if serveErr == nil {
			serveErr = errHTTPStopped
		}
	}

	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), application.shutdownTimeout)
	defer cancel()

	closeErr := application.Close(closeCtx)

	return errors.Join(serveErr, closeErr)
}

func (application *App) Close(ctx context.Context) error {
	application.probe.ready.Store(false)
	httpErr := application.http.Stop(ctx)
	redisErr := application.redis.Close()
	application.postgres.Close()
	application.logger.InfoContext(context.WithoutCancel(ctx), "core stopped")

	if redisErr != nil {
		redisErr = fmt.Errorf("close redis: %w", redisErr)
	}

	return errors.Join(httpErr, redisErr)
}
