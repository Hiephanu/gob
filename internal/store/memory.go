package store

import (
	"context"
	"sort"
	"sync"
	"time"

	"gob/internal/job"
)

// MemoryStore is an in-memory implementation of TaskStore/JobStore/RunStore/OutboxStore,
// useful for tests and local development without a database.
type MemoryStore struct {
	mu       sync.Mutex
	tasks    map[string]*job.Task
	jobs     map[string]*job.Job
	runs     []job.JobResult
	outbox   []OutboxEntry
	outboxID int64
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		tasks: make(map[string]*job.Task),
		jobs:  make(map[string]*job.Job),
	}
}

var _ TaskStore = (*MemoryStore)(nil)
var _ JobStore = (*MemoryStore)(nil)
var _ RunStore = (*MemoryStore)(nil)
var _ OutboxStore = (*MemoryStore)(nil)

// ---- tasks ----

func (s *MemoryStore) ListTasks(_ context.Context) ([]*job.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*job.Task, 0, len(s.tasks))
	for _, t := range s.tasks {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *MemoryStore) GetTask(_ context.Context, name string) (*job.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[name]
	if !ok {
		return nil, ErrNotFound
	}
	return t, nil
}

func (s *MemoryStore) UpsertTask(_ context.Context, t *job.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev, ok := s.tasks[t.Name]
	if !ok {
		s.tasks[t.Name] = t
		return nil
	}
	prev.Schedule = t.Schedule
	prev.URL = t.URL
	prev.Method = t.Method
	prev.Headers = t.Headers
	prev.Payload = t.Payload
	prev.Priority = t.Priority
	prev.MaxRetries = t.MaxRetries
	prev.Enabled = t.Enabled
	return nil
}

func (s *MemoryStore) DeleteTask(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tasks, name)
	return nil
}

func (s *MemoryStore) ToggleTask(_ context.Context, name string, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[name]
	if !ok {
		return ErrNotFound
	}
	t.Enabled = enabled
	if enabled {
		t.NextRun = time.Time{}
	}
	return nil
}

func (s *MemoryStore) UpdateLastRun(_ context.Context, name string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.tasks[name]; ok {
		t.LastRun = at
	}
	return nil
}

func (s *MemoryStore) UpdateNextRun(_ context.Context, name string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.tasks[name]; ok {
		t.NextRun = at
	}
	return nil
}

// ---- jobs ----

func (s *MemoryStore) CreateJob(_ context.Context, j *job.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[j.ID()] = j
	return nil
}

func (s *MemoryStore) DispatchJob(_ context.Context, j *job.Job, outboxPayload []byte) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.jobs[j.ID()]; exists {
		return false, nil
	}
	s.jobs[j.ID()] = j
	s.outboxID++
	s.outbox = append(s.outbox, OutboxEntry{ID: s.outboxID, Payload: outboxPayload})
	return true, nil
}

func (s *MemoryStore) GetJob(_ context.Context, id string) (*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return nil, ErrNotFound
	}
	return j, nil
}

func (s *MemoryStore) MarkRunning(_ context.Context, id, _ string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return ErrNotFound
	}
	j.SetStatus(job.RUNNING)
	j.SetStartedAt(at)
	return nil
}

func (s *MemoryStore) MarkRetrying(_ context.Context, id string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return ErrNotFound
	}
	j.SetStatus(job.RETRYING)
	return nil
}

func (s *MemoryStore) MarkFinished(_ context.Context, id string, status job.JobStatus, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return ErrNotFound
	}
	j.SetStatus(status)
	j.SetCompletedAt(at)
	return nil
}

func (s *MemoryStore) ListJobs(_ context.Context, limit int) ([]*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*job.Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, j)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt().After(out[j].CreatedAt()) })
	return limitSlice(out, limit), nil
}

func (s *MemoryStore) ListJobsByTask(_ context.Context, task string, limit int) ([]*job.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*job.Job, 0)
	for _, j := range s.jobs {
		if j.Name() == task {
			out = append(out, j)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt().After(out[j].CreatedAt()) })
	return limitSlice(out, limit), nil
}

// ---- runs ----

func (s *MemoryStore) RecordRun(_ context.Context, r job.JobResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs = append([]job.JobResult{r}, s.runs...)
	return nil
}

func (s *MemoryStore) ListRuns(_ context.Context, limit int) ([]job.JobResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return limitSlice(s.runs, limit), nil
}

func (s *MemoryStore) ListRunsByTask(_ context.Context, task string, limit int) ([]job.JobResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []job.JobResult
	for _, r := range s.runs {
		if r.TaskName == task {
			out = append(out, r)
		}
	}
	return limitSlice(out, limit), nil
}

func limitSlice[T any](list []T, limit int) []T {
	if limit <= 0 || limit > len(list) {
		limit = len(list)
	}
	return list[:limit]
}

// ---- outbox ----

func (s *MemoryStore) Enqueue(_ context.Context, payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.outboxID++
	s.outbox = append(s.outbox, OutboxEntry{ID: s.outboxID, Payload: payload})
	return nil
}

func (s *MemoryStore) FetchPending(_ context.Context, limit int) ([]OutboxEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []OutboxEntry
	for _, e := range s.outbox {
		if len(out) >= limit {
			break
		}
		out = append(out, e)
	}
	return out, nil
}

func (s *MemoryStore) MarkSent(_ context.Context, ids []int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idSet := make(map[int64]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}
	var filtered []OutboxEntry
	for _, e := range s.outbox {
		if !idSet[e.ID] {
			filtered = append(filtered, e)
		}
	}
	s.outbox = filtered
	return nil
}
