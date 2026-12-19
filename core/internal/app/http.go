package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/SergProg08/english_app/core/config"
)

type HTTPServer struct {
	server   *http.Server
	cancel   context.CancelFunc
	mu       sync.Mutex
	stopping bool
	handlers sync.WaitGroup
}

func NewHTTPServer(address string, handler http.Handler, cfg *config.Global) *HTTPServer {
	ctx, cancel := context.WithCancel(context.Background())
	server := &HTTPServer{cancel: cancel}
	server.server = &http.Server{
		Addr:              address,
		Handler:           server.track(handler),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
		ReadTimeout:       cfg.HTTP.RequestTimeout,
		WriteTimeout:      cfg.HTTP.RequestTimeout * 2,
		IdleTimeout:       time.Minute,
	}

	return server
}

func (server *HTTPServer) Run() error {
	if err := server.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve HTTP: %w", err)
	}

	return nil
}

func (server *HTTPServer) Stop(ctx context.Context) error {
	server.mu.Lock()
	server.stopping = true
	server.mu.Unlock()

	err := server.server.Shutdown(ctx)
	server.cancel()

	if err != nil {
		err = errors.Join(fmt.Errorf("shutdown HTTP: %w", err), server.server.Close())
	}

	done := make(chan struct{})

	go func() { server.handlers.Wait(); close(done) }()

	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()

	select {
	case <-done:
	case <-timer.C:
		err = errors.Join(err, errHTTPDrainTimeout)
	}

	return err
}

func (server *HTTPServer) track(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		server.mu.Lock()
		if server.stopping {
			server.mu.Unlock()
			http.Error(w, "server is stopping", http.StatusServiceUnavailable)

			return
		}

		server.handlers.Add(1)

		server.mu.Unlock()
		defer server.handlers.Done()

		next.ServeHTTP(w, r)
	})
}
