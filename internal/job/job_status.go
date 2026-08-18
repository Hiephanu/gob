package job

import "encoding/json"

type JobStatus int

const (
	Unknown JobStatus = iota
	PENDING
	QUEUED
	RUNNING
	COMPLETED
	FAILED
	RETRYING
)

func (s JobStatus) String() string {
	switch s {
	case PENDING:
		return "PENDING"
	case QUEUED:
		return "QUEUED"
	case RUNNING:
		return "RUNNING"
	case COMPLETED:
		return "COMPLETED"
	case FAILED:
		return "FAILED"
	case RETRYING:
		return "RETRYING"
	default:
		return "UNKNOWN"
	}
}

func (s JobStatus) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.String())
}

func ParseStatus(s string) JobStatus {
	switch s {
	case "PENDING":
		return PENDING
	case "QUEUED":
		return QUEUED
	case "RUNNING":
		return RUNNING
	case "COMPLETED":
		return COMPLETED
	case "FAILED":
		return FAILED
	case "RETRYING":
		return RETRYING
	default:
		return Unknown
	}
}
