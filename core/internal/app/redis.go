package app

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"

	"github.com/SergProg08/english_app/core/config"
)

func OpenRedis(ctx context.Context, cfg *config.Global) (*redis.Client, error) {
	options, err := redis.ParseURL(cfg.RedisURL)
	// Parsing errors can contain credentials; expose only a safe sentinel.
	if err != nil {
		return nil, config.ErrInvalidRedisURL
	}

	options.DialTimeout = cfg.RequestTimeout
	options.ReadTimeout = cfg.RequestTimeout
	options.WriteTimeout = cfg.RequestTimeout
	options.ContextTimeoutEnabled = true
	client := redis.NewClient(options)

	checkCtx, cancel := context.WithTimeout(ctx, cfg.RequestTimeout)
	defer cancel()

	if err := client.Ping(checkCtx).Err(); err != nil {
		_ = client.Close()

		return nil, fmt.Errorf("ping redis: %w", err)
	}

	return client, nil
}
