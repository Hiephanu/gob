package worker

import (
	"context"
	"log"
	"time"

	"gob/internal/job"
	"gob/internal/queue"
	"gob/internal/result"
)

// Worker consumes job messages from Kafka, executes them and reports lifecycle
// events on the results topic. Workers are stateless: they never touch the database.
type Worker struct {
	id      string
	jobs    queue.Consumer[queue.Message]
	retries queue.Producer[queue.Message]
	results queue.Producer[result.Event]
}

func NewWorker(id string, jobs queue.Consumer[queue.Message], retries queue.Producer[queue.Message], results queue.Producer[result.Event]) *Worker {
	return &Worker{id: id, jobs: jobs, retries: retries, results: results}
}

func (w *Worker) Run(ctx context.Context) error {
	log.Printf("worker %s: started", w.id)
	return w.jobs.Subscribe(ctx, w.handle)
}

func (w *Worker) handle(ctx context.Context, m queue.Message) error {
	start := time.Now()
	log.Printf("[worker-%s] job=%s task=%s RUNNING", w.id, m.JobID, m.Task.Name)
	_ = w.results.Produce(ctx, result.Event{
		Type: result.TypeRunning, JobID: m.JobID, TaskName: m.Task.Name, Status: job.RUNNING.String(),
		WorkerID: w.id, StartedAt: start,
	})

	res, err := execTask(ctx, &m.Task, m.Payload)
	if err != nil {
		if m.RetryCount < m.MaxRetries {
			retry := m
			retry.RetryCount++
			if err := w.retries.Produce(ctx, retry); err != nil {
				log.Printf("[worker-%s] job=%s retry produce: %v", w.id, m.JobID, err)
			}
			_ = w.results.Produce(ctx, result.Event{
				Type: result.TypeRetrying, JobID: m.JobID, TaskName: m.Task.Name, Status: job.RETRYING.String(),
				WorkerID: w.id, StartedAt: start, FinishedAt: time.Now(), Error: err.Error(),
			})
			log.Printf("[worker-%s] job=%s failed, retry %d/%d: %v", w.id, m.JobID, retry.RetryCount, m.MaxRetries, err)
			return nil
		}
		_ = w.results.Produce(ctx, result.Event{
			Type: result.TypeResult, JobID: m.JobID, TaskName: m.Task.Name, Status: job.FAILED.String(),
			WorkerID: w.id, StartedAt: start, FinishedAt: time.Now(),
			DurationMS: time.Since(start).Milliseconds(), Response: res, Error: err.Error(),
		})
		log.Printf("[worker-%s] job=%s FAILED: %v", w.id, m.JobID, err)
		return nil
	}

	_ = w.results.Produce(ctx, result.Event{
		Type: result.TypeResult, JobID: m.JobID, TaskName: m.Task.Name, Status: job.COMPLETED.String(),
		WorkerID: w.id, StartedAt: start, FinishedAt: time.Now(),
		DurationMS: time.Since(start).Milliseconds(), Response: res,
	})
	log.Printf("[worker-%s] job=%s COMPLETED (%s)", w.id, m.JobID, time.Since(start).Round(time.Millisecond))
	return nil
}
