package producer

import (
	"context"
	"errors"
	"testing"

	"github.com/segmentio/kafka-go"
	"github.com/workout-diary/workout/internal/models"
)

func TestNewConfiguresKafkaWriter(t *testing.T) {
	publisher := New(nil, []string{"localhost:9092"}, "workout.events")
	if publisher.topic != "workout.events" {
		t.Fatalf("topic = %q", publisher.topic)
	}
	if len(publisher.brokers) != 1 || publisher.brokers[0] != "localhost:9092" {
		t.Fatalf("brokers = %#v", publisher.brokers)
	}
	if publisher.writer == nil || publisher.stopCh == nil {
		t.Fatal("publisher writer and stop channel must be initialized")
	}
	if err := publisher.writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
}

type fakeOutboxStore struct {
	events              []models.OutboxEvent
	pendingErr, markErr error
	marked              []int64
}

func (f *fakeOutboxStore) PendingOutbox(context.Context, int) ([]models.OutboxEvent, error) {
	return f.events, f.pendingErr
}
func (f *fakeOutboxStore) MarkPublished(_ context.Context, id int64) error {
	f.marked = append(f.marked, id)
	return f.markErr
}

type fakeKafkaWriter struct {
	messages []kafka.Message
	err      error
	closed   bool
}

func (f *fakeKafkaWriter) WriteMessages(_ context.Context, m ...kafka.Message) error {
	f.messages = append(f.messages, m...)
	return f.err
}
func (f *fakeKafkaWriter) Close() error { f.closed = true; return nil }

func TestFlushPublishesAndMarksOutboxEvents(t *testing.T) {
	store := &fakeOutboxStore{events: []models.OutboxEvent{{ID: 8, EventID: "event-8", Payload: []byte(`{"ok":true}`)}}}
	writer := &fakeKafkaWriter{}
	p := &OutboxPublisher{store: store, writer: writer, topic: "workout.events"}
	p.flush(context.Background())
	if len(writer.messages) != 1 || string(writer.messages[0].Key) != "event-8" {
		t.Fatalf("published messages=%#v", writer.messages)
	}
	if len(store.marked) != 1 || store.marked[0] != 8 {
		t.Fatalf("marked ids=%v", store.marked)
	}
}
func TestFlushDoesNothingWhenOutboxIsEmpty(t *testing.T) {
	writer := &fakeKafkaWriter{}
	p := &OutboxPublisher{store: &fakeOutboxStore{}, writer: writer}
	p.flush(context.Background())
	if len(writer.messages) != 0 {
		t.Fatalf("unexpected messages: %v", writer.messages)
	}
}
func TestFlushKeepsEventWhenKafkaWriteFails(t *testing.T) {
	store := &fakeOutboxStore{events: []models.OutboxEvent{{ID: 2, EventID: "e2"}}}
	writer := &fakeKafkaWriter{err: errors.New("broker unavailable")}
	p := &OutboxPublisher{store: store, writer: writer}
	p.flush(context.Background())
	if len(store.marked) != 0 {
		t.Fatalf("failed event must not be marked: %v", store.marked)
	}
}
func TestFlushStopsWhenOutboxReadFails(t *testing.T) {
	store := &fakeOutboxStore{pendingErr: errors.New("db unavailable")}
	writer := &fakeKafkaWriter{}
	p := &OutboxPublisher{store: store, writer: writer}
	p.flush(context.Background())
	if len(writer.messages) != 0 {
		t.Fatalf("unexpected messages: %v", writer.messages)
	}
}

func TestFlushContinuesWhenMarkPublishedFails(t *testing.T) {
	store := &fakeOutboxStore{events: []models.OutboxEvent{{ID: 3, EventID: "e3"}}, markErr: errors.New("database update failed")}
	writer := &fakeKafkaWriter{}
	p := &OutboxPublisher{store: store, writer: writer}
	p.flush(context.Background())
	if len(writer.messages) != 1 || len(store.marked) != 1 {
		t.Fatalf("message count=%d, marked=%v", len(writer.messages), store.marked)
	}
}

func TestStopClosesWriterOnlyOnce(t *testing.T) {
	writer := &fakeKafkaWriter{}
	p := &OutboxPublisher{writer: writer, stopCh: make(chan struct{})}
	p.Stop()
	p.Stop()
	if !writer.closed {
		t.Fatal("writer was not closed")
	}
}

func TestCreateTopicReturnsErrorForUnavailableBroker(t *testing.T) {
	p := &OutboxPublisher{brokers: []string{"127.0.0.1:1"}, topic: "test-topic"}
	if err := p.createTopic(); err == nil {
		t.Fatal("expected broker connection error")
	}
}

func TestEnsureTopicStopsWhenContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := &OutboxPublisher{brokers: []string{"127.0.0.1:1"}, topic: "test-topic"}
	p.ensureTopic(ctx)
}

func TestEnsureTopicRetriesUntilSuccess(t *testing.T) {
	p := &OutboxPublisher{topic: "workout.events"}
	calls := 0
	p.ensureTopicWith(context.Background(), func() error {
		calls++
		if calls < 3 {
			return errors.New("broker not ready")
		}
		return nil
	}, 5, 0)
	if calls != 3 {
		t.Fatalf("create topic attempts=%d, want 3", calls)
	}
}

func TestEnsureTopicStopsAfterMaximumAttempts(t *testing.T) {
	p := &OutboxPublisher{topic: "workout.events"}
	calls := 0
	p.ensureTopicWith(context.Background(), func() error { calls++; return errors.New("broker unavailable") }, 4, 0)
	if calls != 4 {
		t.Fatalf("create topic attempts=%d, want 4", calls)
	}
}

func TestEnsureTopicDoesNotAttemptWhenContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := &OutboxPublisher{topic: "workout.events"}
	calls := 0
	p.ensureTopicWith(ctx, func() error { calls++; return nil }, 5, 0)
	if calls != 0 {
		t.Fatalf("create topic attempts=%d, want 0", calls)
	}
}

func TestStartWithCancelledContextAndStop(t *testing.T) {
	p := New(&fakeOutboxStore{}, []string{"127.0.0.1:1"}, "test-topic")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p.Start(ctx)
	p.Stop()
}
