package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/SergProg08/english_app/core/config"
	"github.com/SergProg08/english_app/core/internal/app"
)

var errConfigRequired = errors.New("-config is required")

func main() {
	path := flag.String("config", "", "path to configuration file")

	flag.Parse()

	if err := run(*path); err != nil {
		slog.Error("core stopped", "error", err)
		os.Exit(1)
	}
}

func run(path string) error {
	if path == "" {
		return errConfigRequired
	}

	cfg, err := config.Load(path)
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	service, err := app.New(ctx, cfg)
	if err != nil {
		if ctx.Err() != nil && errors.Is(err, context.Canceled) {
			return nil
		}

		return fmt.Errorf("initialize application: %w", err)
	}

	if err := service.Run(ctx); err != nil {
		return fmt.Errorf("run application: %w", err)
	}

	return nil
}
