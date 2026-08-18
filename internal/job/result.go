package job

import "time"

type RunResult struct {
	StatusCode int               `json:"statusCode,omitempty"`
	Body       string            `json:"body,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
}

type JobResult struct {
	JobID      string        `json:"jobId"`
	TaskName   string        `json:"taskName"`
	Status     JobStatus     `json:"status"`
	WorkerID   string        `json:"workerId"`
	StartedAt  time.Time     `json:"startedAt"`
	FinishedAt time.Time     `json:"finishedAt"`
	Duration   time.Duration `json:"duration"`
	Response   *RunResult    `json:"response,omitempty"`
	Error      string        `json:"error,omitempty"`
}
