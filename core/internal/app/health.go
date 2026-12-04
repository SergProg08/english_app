package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"
)

type Health struct {
	ready   atomic.Bool
	timeout time.Duration
	checks  map[string]func(context.Context) error
	logger  *slog.Logger
}

func NewHealth(
	timeout time.Duration,
	checks map[string]func(context.Context) error,
	logger *slog.Logger,
) *Health {
	return &Health{timeout: timeout, checks: checks, logger: logger}
}

func (health *Health) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		health.respond(w, r, http.StatusOK, map[string]string{"status": "OK"})
	})
	mux.HandleFunc("GET /api/v1/ready", health.readiness)

	return mux
}

func (health *Health) readiness(w http.ResponseWriter, r *http.Request) {
	if !health.ready.Load() {
		health.respond(w, r, http.StatusServiceUnavailable, map[string]string{"status": "FAIL"})

		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), health.timeout)
	defer cancel()

	status := http.StatusOK

	dependencies := make(map[string]bool, len(health.checks))
	for name, check := range health.checks {
		err := check(ctx)

		dependencies[name] = err == nil
		if err != nil {
			status = http.StatusServiceUnavailable
		}
	}

	result := "OK"
	if status != http.StatusOK {
		result = "FAIL"
	}

	health.respond(w, r, status, struct {
		Status       string          `json:"status"`
		Dependencies map[string]bool `json:"dependencies"`
	}{Status: result, Dependencies: dependencies})
}

func (health *Health) respond(w http.ResponseWriter, r *http.Request, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		health.logger.WarnContext(r.Context(), "write health response", "error", err)
	}
}
