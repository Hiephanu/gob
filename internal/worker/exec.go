package worker

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gob/internal/job"
)

var client = &http.Client{Timeout: 30 * time.Second}

func execTask(ctx context.Context, t *job.Task, payload string) (*job.RunResult, error) {
	if t.URL == "" {
		return nil, nil
	}
	method := strings.ToUpper(t.Method)
	if method == "" {
		method = "POST"
	}
	body := payload
	if body == "" {
		body = t.Payload
	}
	req, err := http.NewRequestWithContext(ctx, method, t.URL, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, v := range t.Headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	result := &job.RunResult{StatusCode: resp.StatusCode, Body: string(data)}
	if resp.StatusCode >= 400 {
		return result, fmt.Errorf("webhook %s returned %d", t.URL, resp.StatusCode)
	}
	return result, nil
}
