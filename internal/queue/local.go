package queue

import "context"

// LocalQueue is an in-memory channel transport. Useful for tests and local dev.
type LocalQueue[T any] struct {
	ch chan T
}

func NewLocalQueue[T any](size int) *LocalQueue[T] {
	return &LocalQueue[T]{ch: make(chan T, size)}
}

func (q *LocalQueue[T]) Produce(_ context.Context, m T) error {
	q.ch <- m
	return nil
}

func (q *LocalQueue[T]) Subscribe(ctx context.Context, fn func(ctx context.Context, m T) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m := <-q.ch:
			if err := fn(ctx, m); err != nil {
				return err
			}
		}
	}
}
