package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"gob/internal/env"
	"gob/internal/job"
	"gob/internal/queue"
	"gob/internal/scheduler"
	"gob/internal/store"
)

type Server struct {
	tasks    store.TaskStore
	jobs     store.JobStore
	runs     store.RunStore
	producer queue.Producer[queue.Message]
	mux      *http.ServeMux
}

func NewServer(tasks store.TaskStore, jobs store.JobStore, runs store.RunStore, producer queue.Producer[queue.Message]) *Server {
	srv := &Server{tasks: tasks, jobs: jobs, runs: runs, producer: producer}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/tasks", srv.listTasks)
	mux.HandleFunc("POST /api/tasks", srv.createTask)
	mux.HandleFunc("POST /api/tasks/{name}/run", srv.runTask)
	mux.HandleFunc("POST /api/tasks/{name}/toggle", srv.toggleTask)
	mux.HandleFunc("DELETE /api/tasks/{name}", srv.deleteTask)
	mux.HandleFunc("GET /api/jobs", srv.listJobs)
	mux.HandleFunc("GET /api/jobs/{id}", srv.getJob)
	mux.HandleFunc("GET /api/runs", srv.listRuns)
	mux.HandleFunc("GET /api/runs/{task}", srv.listTaskRuns)
	srv.mux = mux
	return srv
}

func (s *Server) Handler() http.Handler {
	return withCORS(logRequests(s.mux))
}

// ---- tasks ----

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	tasks, err := s.tasks.ListTasks(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, tasks)
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	var t job.Task
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		http.Error(w, "invalid body: "+err.Error(), http.StatusBadRequest)
		return
	}
	if t.Name == "" {
		http.Error(w, "task name is required", http.StatusBadRequest)
		return
	}
	if _, err := scheduler.ParseSchedule(t.Schedule); err != nil {
		http.Error(w, "invalid schedule: "+err.Error(), http.StatusBadRequest)
		return
	}
	if t.Method == "" {
		t.Method = "POST"
	}
	if t.Priority == "" {
		t.Priority = "normal"
	}
	if t.MaxRetries < 0 {
		t.MaxRetries = 0
	}
	if err := s.tasks.UpsertTask(r.Context(), &t); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) runTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.tasks.GetTask(r.Context(), r.PathValue("name"))
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	now := time.Now()
	j := job.NewJob(t.Name, t.Payload, t.Priority, now, t.MaxRetries, now)
	j.SetStatus(job.QUEUED)
	if err := s.jobs.CreateJob(r.Context(), j); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := s.producer.Produce(r.Context(), queue.Message{
		JobID:      j.ID(),
		Task:       *t,
		Payload:    t.Payload,
		Priority:   t.Priority,
		RunAt:      now,
		MaxRetries: t.MaxRetries,
	}); err != nil {
		http.Error(w, "failed to enqueue: "+err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"jobId": j.ID()})
}

func (s *Server) toggleTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.tasks.GetTask(r.Context(), r.PathValue("name"))
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := s.tasks.ToggleTask(r.Context(), t.Name, !t.Enabled); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteTask(w http.ResponseWriter, r *http.Request) {
	if err := s.tasks.DeleteTask(r.Context(), r.PathValue("name")); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- jobs ----

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.jobs.ListJobs(r.Context(), queryLimit(r, 100))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, jobs)
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	j, err := s.jobs.GetJob(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "job not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, j)
}

// ---- runs ----

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.runs.ListRuns(r.Context(), queryLimit(r, 100))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, runs)
}

func (s *Server) listTaskRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.runs.ListRunsByTask(r.Context(), r.PathValue("task"), queryLimit(r, 50))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, runs)
}

func queryLimit(r *http.Request, def int) int {
	q := r.URL.Query().Get("limit")
	if q == "" {
		return def
	}
	if n, err := strconv.Atoi(q); err == nil && n > 0 {
		return n
	}
	return def
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// withCORS allows the web dashboard (Vite dev server or nginx) to call the API cross-origin.
func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		d := time.Since(start)
		// Bỏ qua GET thành công và nhanh (polling của dashboard) để tránh nhiễu log.
		// Bật log đầy đủ bằng HTTP_LOG_FULL=1.
		if env.Get("HTTP_LOG_FULL", "") == "" && r.Method == http.MethodGet && rec.status < http.StatusBadRequest && d < 500*time.Millisecond {
			return
		}
		log.Printf("[api] %s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, d.Round(time.Microsecond))
	})
}
