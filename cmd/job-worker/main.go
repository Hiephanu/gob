package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	"gob/internal/env"
	"gob/internal/queue"
	"gob/internal/result"
	"gob/internal/worker"
)

func main() {
	brokers := env.Brokers("KAFKA_BROKERS", "localhost:9092")
	jobsTopic := env.Get("JOBS_TOPIC", "jobs")
	resultsTopic := env.Get("RESULTS_TOPIC", "jobs.results")
	group := env.Get("WORKER_GROUP", "job-workers")

	id := env.Get("WORKER_ID", "")
	if id == "" {
		host, err := os.Hostname()
		if err != nil {
			host = "worker"
		}
		id = fmt.Sprintf("%s-%d", host, os.Getpid())
	}

	jobs := queue.NewKafkaConsumer[queue.Message](brokers, jobsTopic, group)
	defer func() { _ = jobs.Close() }()
	retries := queue.NewKafkaProducer[queue.Message](brokers, jobsTopic)
	defer func() { _ = retries.Close() }()
	results := queue.NewKafkaProducer[result.Event](brokers, resultsTopic)
	defer func() { _ = results.Close() }()

	w := worker.NewWorker(id, jobs, retries, results)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		if err := w.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("job-worker: %v", err)
		}
	}()

	log.Printf("job-worker %s: started", id)
	env.WaitForShutdown()
	cancel()
	log.Printf("job-worker %s: shutdown complete", id)
}
