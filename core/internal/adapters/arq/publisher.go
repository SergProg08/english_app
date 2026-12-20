package arq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	QueueName       = "english:arq"
	jobKeyPrefix    = "arq:job:"
	resultKeyPrefix = "arq:result:"
	jobTTL          = 24 * time.Hour
	watchAttempts   = 3
)

var errJobExists = errors.New("arq job already exists")

type Publisher struct {
	redis   *redis.Client
	timeout time.Duration
}

type jobBody struct {
	Try       any            `json:"t"`
	Function  string         `json:"f"`
	Args      []any          `json:"a"`
	Kwargs    map[string]any `json:"k"`
	EnqueueMS int64          `json:"et"`
}

type jobResult struct {
	Success bool            `json:"s"`
	Result  json.RawMessage `json:"r"`
}

func NewPublisher(client *redis.Client, timeout time.Duration) (*Publisher, error) {
	if client == nil {
		return nil, fmt.Errorf("arq publisher requires redis")
	}

	if timeout <= 0 {
		return nil, fmt.Errorf("arq publisher requires positive timeout")
	}

	return &Publisher{redis: client, timeout: timeout}, nil
}

func (publisher *Publisher) Enqueue(ctx context.Context, function, jobID string, kwargs map[string]any) error {
	if strings.TrimSpace(function) == "" || strings.TrimSpace(jobID) == "" {
		return fmt.Errorf("enqueue arq job: function and job id are required")
	}

	if kwargs == nil {
		kwargs = map[string]any{}
	}

	ctx, cancel := publisher.withTimeout(ctx)
	defer cancel()

	now := time.Now().UnixMilli()
	body, err := json.Marshal(jobBody{
		Function:  function,
		Args:      []any{},
		Kwargs:    kwargs,
		EnqueueMS: now,
	})
	if err != nil {
		return fmt.Errorf("encode arq job: %w", err)
	}

	jobKey := jobKeyPrefix + jobID
	resultKey := resultKeyPrefix + jobID

	for range watchAttempts {
		err = publisher.redis.Watch(ctx, func(tx *redis.Tx) error {
			exists, existsErr := tx.Exists(ctx, jobKey, resultKey).Result()
			if existsErr != nil {
				return existsErr
			}

			if exists > 0 {
				return errJobExists
			}

			_, pipeErr := tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
				pipe.Set(ctx, jobKey, body, jobTTL)
				pipe.ZAdd(ctx, QueueName, redis.Z{Score: float64(now), Member: jobID})

				return nil
			})

			return pipeErr
		}, jobKey)
		if err == nil || errors.Is(err, errJobExists) {
			return nil
		}

		if !errors.Is(err, redis.TxFailedErr) {
			return fmt.Errorf("enqueue arq job: %w", err)
		}
	}

	return fmt.Errorf("enqueue arq job: %w", redis.TxFailedErr)
}

func (publisher *Publisher) Result(ctx context.Context, jobID string) (bool, json.RawMessage, error) {
	if strings.TrimSpace(jobID) == "" {
		return false, nil, fmt.Errorf("read arq result: job id is required")
	}

	ctx, cancel := publisher.withTimeout(ctx)
	defer cancel()

	raw, err := publisher.redis.Get(ctx, resultKeyPrefix+jobID).Bytes()
	if errors.Is(err, redis.Nil) {
		return false, nil, nil
	}

	if err != nil {
		return false, nil, fmt.Errorf("read arq result: %w", err)
	}

	var payload jobResult
	if err := json.Unmarshal(raw, &payload); err != nil {
		return false, nil, fmt.Errorf("decode arq result: %w", err)
	}

	if !payload.Success {
		return true, payload.Result, fmt.Errorf("arq job failed")
	}

	return true, payload.Result, nil
}

func (publisher *Publisher) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= publisher.timeout {
		return context.WithCancel(ctx)
	}

	return context.WithTimeout(ctx, publisher.timeout)
}
