package queue

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"
)

// KafkaQueue[T] implements both Producer[T] and Consumer[T] on top of a single Kafka topic.
type KafkaQueue[T any] struct {
	writer *kafka.Writer
	reader *kafka.Reader
}

// NewKafkaProducer creates a producer-only handle for topic.
func NewKafkaProducer[T any](brokers []string, topic string) *KafkaQueue[T] {
	return &KafkaQueue[T]{
		writer: &kafka.Writer{
			Addr:         kafka.TCP(brokers...),
			Topic:        topic,
			Balancer:     &kafka.LeastBytes{},
			RequiredAcks: kafka.RequireAll,
		},
	}
}

// NewKafkaConsumer creates a consumer-only handle for topic, joined into consumer group.
func NewKafkaConsumer[T any](brokers []string, topic, group string) *KafkaQueue[T] {
	return &KafkaQueue[T]{
		reader: kafka.NewReader(kafka.ReaderConfig{
			Brokers:     brokers,
			Topic:       topic,
			GroupID:     group,
			MinBytes:    1,
			MaxBytes:    10e6,
			StartOffset: kafka.FirstOffset,
		}),
	}
}

func (q *KafkaQueue[T]) Produce(ctx context.Context, m T) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return q.writer.WriteMessages(ctx, kafka.Message{Value: data})
}

func (q *KafkaQueue[T]) Subscribe(ctx context.Context, fn func(ctx context.Context, m T) error) error {
	for {
		km, err := q.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(2 * time.Second):
			}
			continue
		}
		var m T
		if err := json.Unmarshal(km.Value, &m); err != nil {
			_ = q.reader.CommitMessages(ctx, km)
			continue
		}
		if err := fn(ctx, m); err != nil {
			return err
		}
		if err := q.reader.CommitMessages(ctx, km); err != nil {
			return err
		}
	}
}

func (q *KafkaQueue[T]) Close() error {
	if q.reader != nil {
		return q.reader.Close()
	}
	if q.writer != nil {
		return q.writer.Close()
	}
	return nil
}

// WaitForBrokers polls until at least one broker is reachable or the timeout expires.
// Topics are created automatically by the first producer write / consumer group join
// when auto.create.topics.enable=true (default in the provided docker-compose).
func WaitForBrokers(ctx context.Context, brokers []string, timeout time.Duration) error {
	dctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		if err := probeBroker(dctx, brokers); err == nil {
			return nil
		}
		select {
		case <-dctx.Done():
			return &BrokerTimeoutError{Brokers: brokers}
		case <-ticker.C:
		}
	}
}

func probeBroker(ctx context.Context, brokers []string) error {
	conn, err := kafka.DialContext(ctx, "tcp", brokers[0])
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	return nil
}

type BrokerTimeoutError struct{ Brokers []string }

func (e *BrokerTimeoutError) Error() string {
	return "timed out waiting for kafka broker(s) " + strings.Join(e.Brokers, ",")
}
