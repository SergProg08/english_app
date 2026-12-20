//go:build integration

package test_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/SergProg08/english_app/core/config"
	"github.com/SergProg08/english_app/core/internal/adapters/arq"
	"github.com/SergProg08/english_app/core/internal/app"
)

func TestARQ_GoEnqueueCheckInfrastructure(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load("../../deployments/local.yaml")
	if err != nil {
		t.Fatal(err)
	}

	cache, err := app.OpenRedis(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cache.Close() }()

	publisher, err := arq.NewPublisher(cache, cfg.HTTP.RequestTimeout)
	if err != nil {
		t.Fatal(err)
	}

	jobID := fmt.Sprintf("check_infrastructure:%s:%d", t.Name(), time.Now().UnixNano())
	if err := publisher.Enqueue(t.Context(), "check_infrastructure", jobID, nil); err != nil {
		t.Fatal(err)
	}

	result := waitForARQResult(t, publisher, jobID)
	if string(result) != "true" {
		t.Fatalf("check_infrastructure result = %s, want true", result)
	}

	if err := publisher.Enqueue(t.Context(), "check_infrastructure", jobID, nil); err != nil {
		t.Fatalf("repeat enqueue must succeed: %v", err)
	}

	repeated := waitForARQResult(t, publisher, jobID)
	if string(repeated) != "true" {
		t.Fatalf("repeat enqueue changed result to %s", repeated)
	}
}

func waitForARQResult(t *testing.T, publisher *arq.Publisher, jobID string) json.RawMessage {
	t.Helper()

	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		ready, result, err := publisher.Result(t.Context(), jobID)
		if err != nil {
			t.Fatal(err)
		}

		if ready {
			return result
		}

		time.Sleep(200 * time.Millisecond)
	}

	t.Fatalf("timed out waiting for arq result %s", jobID)

	return nil
}

func TestARQ_JobBodyIsJSON(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load("../../deployments/local.yaml")
	if err != nil {
		t.Fatal(err)
	}

	cache, err := app.OpenRedis(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cache.Close() }()

	publisher, err := arq.NewPublisher(cache, cfg.HTTP.RequestTimeout)
	if err != nil {
		t.Fatal(err)
	}

	jobID := fmt.Sprintf("check_infrastructure:json:%d", time.Now().UnixNano())
	if err := publisher.Enqueue(t.Context(), "check_infrastructure", jobID, nil); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	raw, err := cache.Get(ctx, "arq:job:"+jobID).Bytes()
	if err != nil {
		// The live worker may already have consumed the job; the result must still be JSON-decodable.
		waitForARQResult(t, publisher, jobID)

		return
	}

	if len(raw) == 0 || raw[0] != '{' {
		t.Fatalf("job body must be JSON, got %q", raw)
	}

	waitForARQResult(t, publisher, jobID)
}
