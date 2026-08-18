package result

import (
	"context"
	"log"
	"time"

	"gob/internal/job"
	"gob/internal/queue"
	"gob/internal/store"
)

const (
	TypeRunning  = "running"
	TypeRetrying = "retrying"
	TypeResult   = "result"
)

// Event is published by workers on the results topic and consumed by the scheduler's result sink.
type Event struct {
	Type       string         `json:"type"`
	JobID      string         `json:"jobId"`
	TaskName   string         `json:"taskName"`
	Status     string         `json:"status"`
	WorkerID   string         `json:"workerId"`
	StartedAt  time.Time      `json:"startedAt"`
	FinishedAt time.Time      `json:"finishedAt"`
	DurationMS int64          `json:"durationMs"`
	Response   *job.RunResult `json:"response,omitempty"`
	Error      string         `json:"error,omitempty"`
}

// Sink applies worker events to the database. It is the only component besides the API
// that writes to the store, keeping workers stateless.
type Sink struct {
	jobs store.JobStore
	runs store.RunStore
}

func NewSink(jobs store.JobStore, runs store.RunStore) *Sink {
	return &Sink{jobs: jobs, runs: runs}
}

func (s *Sink) Apply(ctx context.Context, ev Event) error {
	switch ev.Type {
	case TypeRunning:
		return s.jobs.MarkRunning(ctx, ev.JobID, ev.WorkerID, ev.StartedAt)
	case TypeRetrying:
		return s.jobs.MarkRetrying(ctx, ev.JobID, time.Now())
	case TypeResult:
		status := job.ParseStatus(ev.Status)
		finished := ev.FinishedAt
		if finished.IsZero() {
			finished = time.Now()
		}
		if status == job.COMPLETED || status == job.FAILED {
			if err := s.jobs.MarkFinished(ctx, ev.JobID, status, finished); err != nil {
				return err
			}
		}
		return s.runs.RecordRun(ctx, job.JobResult{
			JobID:      ev.JobID,
			TaskName:   ev.TaskName,
			Status:     status,
			WorkerID:   ev.WorkerID,
			StartedAt:  ev.StartedAt,
			FinishedAt: finished,
			Duration:   time.Duration(ev.DurationMS) * time.Millisecond,
			Response:   ev.Response,
			Error:      ev.Error,
		})
	default:
		return nil
	}
}

// Run consumes the results topic until ctx is cancelled.
func (s *Sink) Run(ctx context.Context, events queue.Consumer[Event]) error {
	return events.Subscribe(ctx, func(ctx context.Context, ev Event) error {
		if err := s.Apply(ctx, ev); err != nil {
			log.Printf("result: apply event %s job=%s: %v", ev.Type, ev.JobID, err)
		}
		return nil
	})
}
