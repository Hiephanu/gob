package job

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Job struct {
	id          string
	name        string
	payload     string
	status      JobStatus
	priority    string
	runAt       time.Time
	retryCount  int
	maxRetries  int
	createdAt   time.Time
	updatedAt   time.Time
	startedAt   time.Time
	completedAt time.Time
}

func NewJob(name string, payload string, priority string, runAt time.Time, maxRetries int, startAt time.Time) *Job {
	return &Job{
		id:         uuid.NewString(),
		name:       name,
		payload:    payload,
		status:     PENDING,
		priority:   priority,
		runAt:      runAt,
		maxRetries: maxRetries,
		createdAt:  startAt,
		updatedAt:  startAt,
	}
}

// NewIdempotentJob creates a job with a deterministic ID derived from (taskName, nextRun).
// Dispatching the same task at the same scheduled time always produces the same ID,
// making duplicate dispatches idempotent at the DB level (ON CONFLICT DO NOTHING).
func NewIdempotentJob(name string, payload string, priority string, nextRun time.Time, maxRetries int, startAt time.Time) *Job {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%s", name, nextRun.UTC().Format(time.RFC3339Nano))))
	id := hex.EncodeToString(h[:])
	return &Job{
		id:         id,
		name:       name,
		payload:    payload,
		status:     PENDING,
		priority:   priority,
		runAt:      startAt,
		maxRetries: maxRetries,
		createdAt:  startAt,
		updatedAt:  startAt,
	}
}

// RestoreJob rebuilds a Job persisted in storage (does not generate a new id).
func RestoreJob(id, name, payload string, status JobStatus, priority string, runAt time.Time, retryCount, maxRetries int, createdAt, updatedAt, startedAt, completedAt time.Time) *Job {
	return &Job{
		id:          id,
		name:        name,
		payload:     payload,
		status:      status,
		priority:    priority,
		runAt:       runAt,
		retryCount:  retryCount,
		maxRetries:  maxRetries,
		createdAt:   createdAt,
		updatedAt:   updatedAt,
		startedAt:   startedAt,
		completedAt: completedAt,
	}
}

func (j *Job) ID() string           { return j.id }
func (j *Job) Name() string         { return j.name }
func (j *Job) Payload() string      { return j.payload }
func (j *Job) Status() JobStatus    { return j.status }
func (j *Job) Priority() string     { return j.priority }
func (j *Job) RunAt() time.Time     { return j.runAt }
func (j *Job) RetryCount() int      { return j.retryCount }
func (j *Job) MaxRetries() int      { return j.maxRetries }
func (j *Job) CreatedAt() time.Time { return j.createdAt }
func (j *Job) UpdatedAt() time.Time { return j.updatedAt }
func (j *Job) StartedAt() time.Time { return j.startedAt }
func (j *Job) CompletedAt() time.Time {
	return j.completedAt
}

func (j *Job) SetStatus(s JobStatus) {
	j.status = s
	j.updatedAt = time.Now()
}

func (j *Job) SetStartedAt(t time.Time) {
	j.startedAt = t
}

func (j *Job) SetCompletedAt(t time.Time) {
	j.completedAt = t
}

func (j *Job) IncRetry() {
	j.retryCount++
	j.updatedAt = time.Now()
}

func (j *Job) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		ID          string    `json:"id"`
		Name        string    `json:"name"`
		Payload     string    `json:"payload"`
		Status      JobStatus `json:"status"`
		Priority    string    `json:"priority"`
		RunAt       time.Time `json:"runAt"`
		RetryCount  int       `json:"retryCount"`
		MaxRetries  int       `json:"maxRetries"`
		CreatedAt   time.Time `json:"createdAt"`
		UpdatedAt   time.Time `json:"updatedAt"`
		StartedAt   time.Time `json:"startedAt,omitempty"`
		CompletedAt time.Time `json:"completedAt,omitempty"`
	}{
		ID:          j.id,
		Name:        j.name,
		Payload:     j.payload,
		Status:      j.status,
		Priority:    j.priority,
		RunAt:       j.runAt,
		RetryCount:  j.retryCount,
		MaxRetries:  j.maxRetries,
		CreatedAt:   j.createdAt,
		UpdatedAt:   j.updatedAt,
		StartedAt:   j.startedAt,
		CompletedAt: j.completedAt,
	})
}
