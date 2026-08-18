package config

import (
	"encoding/json"
	"os"

	"gob/internal/job"
)

func LoadTasks(path string) ([]*job.Task, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var tasks []*job.Task
	if err := json.Unmarshal(data, &tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}
