package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"gob/internal/env"
	"gob/internal/queue"
	"gob/internal/result"
	"gob/internal/scheduler"
	"gob/internal/store"
)

func main() {
	dbURL := env.Get("DATABASE_URL", "postgres://gob:gob@localhost:5432/gob?sslmode=disable")
	brokers := env.Brokers("KAFKA_BROKERS", "localhost:9092")
	for _, b := range brokers {
		fmt.Println(b)
	}
	jobsTopic := env.Get("JOBS_TOPIC", "jobs")
	resultsTopic := env.Get("RESULTS_TOPIC", "jobs.results")
	tick := env.Duration("GOB_TICK", 30*time.Second)

	st, err := store.OpenWithRetry(dbURL, 60*time.Second)
	if err != nil {
		log.Fatalf("job-scheduler: %v", err)
	}
	defer func() { _ = st.Close() }()

	wctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	if err := queue.WaitForBrokers(wctx, brokers, 60*time.Second); err != nil {
		log.Printf("job-scheduler: kafka not ready: %v", err)
	}
	cancel()

	producer := queue.NewKafkaProducer[queue.Message](brokers, jobsTopic)
	defer func() { _ = producer.Close() }()

	poller := scheduler.NewOutboxPoller(st, producer)
	poller.Start()
	defer poller.Stop()

	sched := scheduler.NewScheduler(st, st)
	sched.SetTick(tick)
	sched.Start()

	ctx, cancelRun := context.WithCancel(context.Background())
	sink := result.NewSink(st, st)
	events := queue.NewKafkaConsumer[result.Event](brokers, resultsTopic, "job-scheduler-results")
	defer func() { _ = events.Close() }()
	go func() {
		if err := sink.Run(ctx, events); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("job-scheduler: result sink: %v", err)
		}
	}()

	log.Printf("job-scheduler: started (tick=%s)", tick)
	env.WaitForShutdown()
	cancelRun()
	poller.Stop()
	sched.Stop()
	log.Println("job-scheduler: shutdown complete")
}
