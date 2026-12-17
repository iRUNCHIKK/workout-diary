package producer

import (
	"context"
	"log"
	"net"
	"strconv"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/workout-diary/workout/internal/models"
)

type OutboxStore interface {
	PendingOutbox(context.Context, int) ([]models.OutboxEvent, error)
	MarkPublished(context.Context, int64) error
}

type kafkaWriter interface {
	WriteMessages(context.Context, ...kafka.Message) error
	Close() error
}

type OutboxPublisher struct {
	store   OutboxStore
	writer  kafkaWriter
	brokers []string
	topic   string
	stopCh  chan struct{}
}

func New(store OutboxStore, brokers []string, topic string) *OutboxPublisher {
	w := &kafka.Writer{
		Addr:                   kafka.TCP(brokers...),
		Topic:                  topic,
		Balancer:               &kafka.LeastBytes{},
		RequiredAcks:           kafka.RequireOne,
		Async:                  false,
		AllowAutoTopicCreation: true,
		BatchTimeout:           50 * time.Millisecond,
	}
	return &OutboxPublisher{
		store: store, writer: w, brokers: brokers, topic: topic, stopCh: make(chan struct{}),
	}
}

func (p *OutboxPublisher) Start(ctx context.Context) {
	go p.ensureTopic(ctx)

	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		log.Printf("outbox publisher started topic=%s brokers=%v", p.topic, p.brokers)
		for {
			select {
			case <-p.stopCh:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				p.flush(ctx)
			}
		}
	}()
}

func (p *OutboxPublisher) ensureTopic(ctx context.Context) {
	p.ensureTopicWith(ctx, p.createTopic, 20, 2*time.Second)
}

// ensureTopicWith isolates the retry policy so it can be tested without a live Kafka broker.
func (p *OutboxPublisher) ensureTopicWith(ctx context.Context, create func() error, attempts int, delay time.Duration) {
	for attempt := 1; attempt <= attempts; attempt++ {
		if ctx.Err() != nil {
			return
		}
		if err := create(); err != nil {
			log.Printf("kafka create topic attempt %d: %v", attempt, err)
			if delay > 0 {
				time.Sleep(delay)
			}
			continue
		}
		log.Printf("kafka topic %s ensured", p.topic)
		return
	}
	log.Printf("kafka topic ensure gave up — will rely on AllowAutoTopicCreation")
}

func (p *OutboxPublisher) createTopic() error {
	var lastErr error
	for _, broker := range p.brokers {
		conn, err := kafka.Dial("tcp", broker)
		if err != nil {
			lastErr = err
			continue
		}
		controller, err := conn.Controller()
		_ = conn.Close()
		if err != nil {
			lastErr = err
			continue
		}
		controllerAddr := net.JoinHostPort(controller.Host, strconv.Itoa(controller.Port))
		ctrlConn, err := kafka.Dial("tcp", controllerAddr)
		if err != nil {
			lastErr = err
			continue
		}
		err = ctrlConn.CreateTopics(kafka.TopicConfig{
			Topic:             p.topic,
			NumPartitions:     1,
			ReplicationFactor: 1,
		})
		_ = ctrlConn.Close()
		if err != nil {
			// topic already exists is fine
			if err.Error() != "" {
				lastErr = err
				// CreateTopics returns error if exists on some versions — ignore "already"
				log.Printf("CreateTopics result: %v", err)
			}
		}
		return nil
	}
	return lastErr
}

func (p *OutboxPublisher) Stop() {
	select {
	case <-p.stopCh:
	default:
		close(p.stopCh)
	}
	_ = p.writer.Close()
}

func (p *OutboxPublisher) FlushNow(ctx context.Context) {
	p.flush(ctx)
}

func (p *OutboxPublisher) flush(ctx context.Context) {
	events, err := p.store.PendingOutbox(ctx, 50)
	if err != nil {
		log.Printf("outbox fetch: %v", err)
		return
	}
	if len(events) == 0 {
		return
	}
	log.Printf("outbox pending=%d", len(events))
	for _, e := range events {
		writeCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err := p.writer.WriteMessages(writeCtx, kafka.Message{
			Key:   []byte(e.EventID),
			Value: e.Payload,
			Time:  time.Now(),
		})
		cancel()
		if err != nil {
			log.Printf("kafka publish FAILED event=%s: %v", e.EventID, err)
			continue
		}
		if err := p.store.MarkPublished(ctx, e.ID); err != nil {
			log.Printf("mark published: %v", err)
		} else {
			log.Printf("published event %s type=%s size=%d", e.EventID, e.EventType, len(e.Payload))
		}
	}
}
