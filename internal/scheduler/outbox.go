package scheduler

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"gob/internal/queue"
	"gob/internal/store"
)

const (
	outboxPollInterval = 1 * time.Second
	outboxBatchSize    = 50
)

// OutboxPoller reads pending messages from the outbox table and publishes them to Kafka.
// This implements the Transactional Outbox pattern: dispatch() writes to DB (atomic with job create),
// and this poller reliably delivers to Kafka, retrying until success.
type OutboxPoller struct {
	store store.OutboxStore
	prod  queue.Producer[queue.Message]
	stop  chan struct{}
	wg    sync.WaitGroup
}

func NewOutboxPoller(s store.OutboxStore, p queue.Producer[queue.Message]) *OutboxPoller {
	return &OutboxPoller{
		store: s,
		prod:  p,
		stop:  make(chan struct{}),
	}
}

func (o *OutboxPoller) Start() {
	o.wg.Add(1)
	go o.run()
}

func (o *OutboxPoller) Stop() {
	close(o.stop)
	o.wg.Wait()
}

func (o *OutboxPoller) run() {
	defer o.wg.Done()
	ticker := time.NewTicker(outboxPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-o.stop:
			return
		case <-ticker.C:
			o.poll()
		}
	}
}

func (o *OutboxPoller) poll() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	entries, err := o.store.FetchPending(ctx, outboxBatchSize)
	if err != nil {
		log.Printf("outbox: fetch pending: %v", err)
		return
	}
	if len(entries) == 0 {
		return
	}

	var sent []int64
	for _, e := range entries {
		var msg queue.Message
		if err := json.Unmarshal(e.Payload, &msg); err != nil {
			log.Printf("outbox: unmarshal entry %d: %v", e.ID, err)
			sent = append(sent, e.ID) // skip unparseable entries
			continue
		}
		if err := o.prod.Produce(ctx, msg); err != nil {
			log.Printf("outbox: produce entry %d: %v", e.ID, err)
			break // stop batch, retry next poll
		}
		sent = append(sent, e.ID)
	}

	if len(sent) > 0 {
		if err := o.store.MarkSent(ctx, sent); err != nil {
			log.Printf("outbox: mark sent: %v", err)
		}
	}
}
