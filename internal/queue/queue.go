package queue

import (
	"context"
	"time"

	"gob/internal/job"
)

// Message is the unit of work published to the job topic and consumed by workers.
type Message struct {
	JobID      string    `json:"jobId"`
	Task       job.Task  `json:"task"`
	Payload    string    `json:"payload"`
	Priority   string    `json:"priority"`
	RunAt      time.Time `json:"runAt"`
	MaxRetries int       `json:"maxRetries"`
	RetryCount int       `json:"retryCount"`
}

type Producer[T any] interface {
	Produce(ctx context.Context, m T) error
}

type Consumer[T any] interface {
	Subscribe(ctx context.Context, fn func(ctx context.Context, m T) error) error
}
