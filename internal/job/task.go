package job

import "time"

type Task struct {
	Name       string            `json:"name"`
	Schedule   string            `json:"schedule"`
	URL        string            `json:"url,omitempty"`
	Method     string            `json:"method,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Payload    string            `json:"payload,omitempty"`
	Priority   string            `json:"priority,omitempty"`
	MaxRetries int               `json:"maxRetries,omitempty"`
	Enabled    bool              `json:"enabled"`
	LastRun    time.Time         `json:"lastRun,omitempty"`
	NextRun    time.Time         `json:"nextRun,omitempty"`
}
