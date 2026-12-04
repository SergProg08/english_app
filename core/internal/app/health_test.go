package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHealth_Handler(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		path        string
		ready       bool
		unavailable bool
		want        int
	}{
		{name: "success_liveness_independent_of_stores", path: "/api/v1/health", unavailable: true, want: http.StatusOK},
		{name: "success_readiness", path: "/api/v1/ready", ready: true, want: http.StatusOK},
		{name: "fail_draining", path: "/api/v1/ready", want: http.StatusServiceUnavailable},
		{
			name: "fail_store_unavailable", path: "/api/v1/ready",
			ready: true, unavailable: true, want: http.StatusServiceUnavailable,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calls := 0
			health := NewHealth(time.Second, map[string]func(context.Context) error{
				"postgres": func(context.Context) error {
					calls++

					if tt.unavailable {
						return errors.New("secret database details")
					}

					return nil
				},
			}, slog.New(slog.DiscardHandler))
			health.ready.Store(tt.ready)

			response := httptest.NewRecorder()

			health.Handler().ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil))

			if response.Code != tt.want {
				t.Fatalf("status %d, want %d", response.Code, tt.want)
			}

			if (tt.path != "/api/v1/ready" || !tt.ready) && calls != 0 {
				t.Fatal("liveness and drain must not query stores")
			}

			if tt.path == "/api/v1/ready" && tt.ready && calls != 1 {
				t.Fatal("readiness must query store")
			}
		})
	}
}
