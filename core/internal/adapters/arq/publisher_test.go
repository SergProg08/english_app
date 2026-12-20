package arq_test

import (
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/SergProg08/english_app/core/internal/adapters/arq"
)

func TestNewPublisher(t *testing.T) {
	t.Parallel()

	publisher, err := arq.NewPublisher(nil, time.Second)
	if err == nil || publisher != nil {
		t.Fatal("nil redis must be rejected")
	}

	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() { _ = client.Close() })

	publisher, err = arq.NewPublisher(client, 0)
	if err == nil || publisher != nil {
		t.Fatal("non-positive timeout must be rejected")
	}

	publisher, err = arq.NewPublisher(client, time.Second)
	if err != nil || publisher == nil {
		t.Fatalf("valid publisher: %v", err)
	}
}
