package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/SergProg08/english_app/core/config"
)

func TestHTTPServer_Stop(t *testing.T) {
	t.Parallel()

	var listenConfig net.ListenConfig

	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	finished := make(chan struct{})
	handler := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(finished)
	})
	server := NewHTTPServer(listener.Addr().String(), handler, &config.Global{
		HTTP: config.HTTP{
			ReadHeaderTimeout: time.Second,
			RequestTimeout:    time.Second,
		},
	})

	serving := make(chan error, 1)
	go func() { serving <- server.server.Serve(listener) }()

	url := "http://" + listener.Addr().String()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	client := &http.Client{Timeout: 3 * time.Second}

	responseDone := make(chan struct{})
	go func() {
		defer close(responseDone)

		response, requestErr := client.Do(request)
		if requestErr == nil {
			_ = response.Body.Close()
		}
	}()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("handler did not start")
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err = server.Stop(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Stop() = %v, want cancellation", err)
	}

	select {
	case <-finished:
	default:
		t.Fatal("Stop must cancel and drain the active handler")
	}

	if err := <-serving; !errors.Is(err, http.ErrServerClosed) {
		t.Fatalf("Serve() = %v", err)
	}

	<-responseDone
}
