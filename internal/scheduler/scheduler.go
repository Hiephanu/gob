package scheduler

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"gob/internal/job"
	"gob/internal/queue"
	"gob/internal/store"
)

type Scheduler struct {
	tasks store.TaskStore
	jobs  store.JobStore
	tick  time.Duration
	stop  chan struct{}
	wg    sync.WaitGroup
}

func NewScheduler(tasks store.TaskStore, jobs store.JobStore) *Scheduler {
	return &Scheduler{
		tasks: tasks,
		jobs:  jobs,
		tick:  30 * time.Second,
		stop:  make(chan struct{}),
	}
}

func (s *Scheduler) SetTick(d time.Duration) {
	if d > 0 {
		s.tick = d
	}
}

func (s *Scheduler) Start() {
	s.wg.Add(1)
	go s.run()
}

func (s *Scheduler) Stop() {
	close(s.stop)
	s.wg.Wait()
}

func (s *Scheduler) run() {
	defer s.wg.Done()
	s.dispatch()
	ticker := time.NewTicker(s.tick)
	defer ticker.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
			s.dispatch()
		}
	}
}

func (s *Scheduler) dispatch() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tasks, err := s.tasks.ListTasks(ctx)
	if err != nil {
		log.Printf("scheduler: list tasks: %v", err)
		return
	}

	now := time.Now()
	for _, t := range tasks {
		if !t.Enabled {
			continue
		}
		sched, err := ParseSchedule(t.Schedule)
		if err != nil {
			log.Printf("scheduler: task %q schedule %q: %v", t.Name, t.Schedule, err)
			continue
		}
		due := t.NextRun.IsZero() || !now.Before(t.NextRun)
		if !due {
			continue
		}

		next := sched.Next(now)
		j := job.NewIdempotentJob(t.Name, t.Payload, t.Priority, next, t.MaxRetries, now)
		j.SetStatus(job.QUEUED)

		msg := queue.Message{
			JobID:      j.ID(),
			Task:       *t,
			Payload:    t.Payload,
			Priority:   t.Priority,
			RunAt:      now,
			MaxRetries: t.MaxRetries,
		}
		payload, err := json.Marshal(msg)
		if err != nil {
			log.Printf("scheduler: marshal message %q: %v", t.Name, err)
			continue
		}

		inserted, err := s.jobs.DispatchJob(ctx, j, payload)
		if err != nil {
			log.Printf("scheduler: dispatch job %q: %v", t.Name, err)
			continue
		}
		if !inserted {
			continue
		}

		if err := s.tasks.UpdateNextRun(ctx, t.Name, next); err != nil {
			log.Printf("scheduler: update next_run %q: %v", t.Name, err)
		}
		if err := s.tasks.UpdateLastRun(ctx, t.Name, now); err != nil {
			log.Printf("scheduler: update last_run %q: %v", t.Name, err)
		}
		log.Printf("scheduler: dispatched job=%s task=%s next=%s", j.ID(), t.Name, next.Format("15:04:05"))
	}
}
