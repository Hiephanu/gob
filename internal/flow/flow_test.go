package flow_test

import (
	"context"
	"testing"
	"time"

	"gob/internal/job"
	"gob/internal/queue"
	"gob/internal/result"
	"gob/internal/scheduler"
	"gob/internal/store"
	"gob/internal/worker"
)

// TestEndToEnd wires scheduler -> outbox -> poller -> job queue -> worker -> results queue -> sink
// over in-memory transports and verifies the whole pipeline persists the run.
func TestEndToEnd(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	st := store.NewMemoryStore()
	if err := st.UpsertTask(ctx, &job.Task{
		Name: "hello", Schedule: "@every 1m", Payload: `{"msg":"hi"}`, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}

	jobsQ := queue.NewLocalQueue[queue.Message](16)
	resultsQ := queue.NewLocalQueue[result.Event](16)

	poller := scheduler.NewOutboxPoller(st, jobsQ)
	poller.Start()
	defer poller.Stop()

	sched := scheduler.NewScheduler(st, st)
	sched.SetTick(50 * time.Millisecond)
	sched.Start()
	defer sched.Stop()

	w := worker.NewWorker("test-worker", jobsQ, jobsQ, resultsQ)
	sink := result.NewSink(st, st)

	go func() { _ = w.Run(ctx) }()
	go func() { _ = sink.Run(ctx, resultsQ) }()

	waitFor(t, 3*time.Second, func() bool {
		runs, _ := st.ListRuns(ctx, 10)
		jobs, _ := st.ListJobs(ctx, 10)
		task, err := st.GetTask(ctx, "hello")
		return len(runs) == 1 &&
			len(jobs) == 1 &&
			jobs[0].Status() == job.COMPLETED &&
			runs[0].Status == job.COMPLETED &&
			err == nil && !task.LastRun.IsZero()
	})
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("condition not met before deadline")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
