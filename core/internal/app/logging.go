package app

import (
	"log/slog"
	"os"

	"github.com/SergProg08/english_app/core/config"
)

func NewLogger(cfg *config.Global) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel})).With("service", "core")
}
