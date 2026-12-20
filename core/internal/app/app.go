package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/SergProg08/english_app/core/config"
	"github.com/SergProg08/english_app/core/internal/adapters/arq"
	"github.com/SergProg08/english_app/core/internal/adapters/smtp"
	httpapi "github.com/SergProg08/english_app/core/internal/handlers/http"
	userrepo "github.com/SergProg08/english_app/core/internal/repositories/user"
	"github.com/SergProg08/english_app/core/internal/use_cases/auth"
)

type App struct {
	http            *HTTPServer
	probe           *Health
	postgres        *pgxpool.Pool
	redis           *redis.Client
	queue           *arq.Publisher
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

	queue, err := arq.NewPublisher(cache, cfg.HTTP.RequestTimeout)
	if err != nil {
		_ = cache.Close()
		postgres.Close()

		return nil, fmt.Errorf("initialize arq publisher: %w", err)
	}

	secret, err := authSecret(cfg, logger)
	if err != nil {
		_ = cache.Close()
		postgres.Close()

		return nil, err
	}

	probe := NewHealth(cfg.HTTP.RequestTimeout, map[string]func(context.Context) error{
		"postgres": postgres.Ping,
		"redis": func(ctx context.Context) error {
			if err := cache.Ping(ctx).Err(); err != nil {
				return fmt.Errorf("ping redis: %w", err)
			}

			return nil
		},
	}, logger)

	mailer, err := smtp.NewSender(cfg.SMTP.Address, cfg.SMTP.From, cfg.HTTP.RequestTimeout, cfg.Auth.CodeTTL)
	if err != nil {
		_ = cache.Close()
		postgres.Close()

		return nil, fmt.Errorf("initialize smtp sender: %w", err)
	}

	authService := auth.New(
		userrepo.New(postgres),
		mailer,
		secret,
		cfg.Auth.CodeTTL,
		cfg.Auth.SessionTTL,
		cfg.Auth.SessionRefresh,
	)
	handler := httpapi.NewMux(
		probe.Handler(),
		httpapi.NewAuthHandler(authService, logger, cfg.Auth.CookieSecure, cfg.HTTP.RequestTimeout),
	)

	return &App{
		http:  NewHTTPServer(cfg.HTTP.Address, handler, cfg),
		probe: probe, postgres: postgres, redis: cache, queue: queue, logger: logger,
		shutdownTimeout: cfg.HTTP.ShutdownTimeout,
	}, nil
}

// Queue returns the ARQ publisher assembled for worker jobs.
func (application *App) Queue() *arq.Publisher {
	return application.queue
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

func authSecret(cfg *config.Global, logger *slog.Logger) ([]byte, error) {
	if secret := strings.TrimSpace(cfg.AuthCodeSecret); secret != "" {
		return []byte(secret), nil
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, fmt.Errorf("generate auth code secret: %w", err)
	}

	logger.Info("generated ephemeral auth code secret")

	return []byte(hex.EncodeToString(raw)), nil
}
