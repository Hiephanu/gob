package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"gob/api"
	"gob/internal/env"
	"gob/internal/queue"
	"gob/internal/store"
)

func main() {
	addr := env.Get("HTTP_ADDR", ":8080")
	dbURL := env.Get("DATABASE_URL", "postgres://gob:gob@localhost:5432/gob?sslmode=disable")
	brokers := env.Brokers("KAFKA_BROKERS", "localhost:9092")
	jobsTopic := env.Get("JOBS_TOPIC", "jobs")

	st, err := store.OpenWithRetry(dbURL, 60*time.Second)
	if err != nil {
		log.Fatalf("job-api: %v", err)
	}
	defer func() { _ = st.Close() }()

	producer := queue.NewKafkaProducer[queue.Message](brokers, jobsTopic)
	defer func() { _ = producer.Close() }()

	srv := &http.Server{Addr: addr, Handler: api.NewServer(st, st, st, producer).Handler()}
	go func() {
		log.Printf("job-api: listening on %s", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("job-api: %v", err)
		}
	}()

	env.WaitForShutdown()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	log.Println("job-api: shutdown complete")
}
