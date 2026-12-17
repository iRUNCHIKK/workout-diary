package consumer

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
)

func TestDecodeEvent(t *testing.T) {
	raw := []byte(`{"event_id":"evt-1","event_type":"workout.completed","workout_id":"12","user_id":"1","title":"Leg day","total_volume":1250.5,"total_sets":4,"total_exercises":2}`)
	got, err := decodeEvent(raw)
	if err != nil {
		t.Fatalf("decodeEvent() error = %v", err)
	}
	if got.EventID != "evt-1" || got.WorkoutID != "12" || got.UserID != "1" || got.TotalSets != 4 {
		t.Fatalf("decoded event = %#v", got)
	}
	if got.TotalVolume != 1250.5 || got.Title != "Leg day" {
		t.Fatalf("decoded metrics = %#v", got)
	}
}

func TestDecodeEventRejectsMalformedJSON(t *testing.T) {
	if _, err := decodeEvent([]byte(`{"event_id":`)); err == nil {
		t.Fatal("expected JSON decoding error")
	}
}

func TestIsProcessableEvent(t *testing.T) {
	valid := eventPayload{EventID: "evt", EventType: "workout.completed", WorkoutID: "1", UserID: "1"}
	if !isProcessableEvent(valid) {
		t.Fatal("complete workout.completed event must be processable")
	}
	cases := []eventPayload{
		{EventID: "evt", EventType: "workout.started", WorkoutID: "1", UserID: "1"},
		{EventType: "workout.completed", WorkoutID: "1", UserID: "1"},
		{EventID: "evt", EventType: "workout.completed", UserID: "1"},
		{EventID: "evt", EventType: "workout.completed", WorkoutID: "1"},
	}
	for i, tc := range cases {
		if isProcessableEvent(tc) {
			t.Errorf("case %d unexpectedly processable: %#v", i, tc)
		}
	}
}

type fakeEventStore struct {
	processed                                                           bool
	isProcessedErr, saveSummaryErr, saveProgressErr, upsertErr, markErr error
	summaries, progresses, upserts, marks                               int
	summaryCompletedAt                                                  time.Time
}

func (f *fakeEventStore) IsProcessed(context.Context, string) (bool, error) {
	return f.processed, f.isProcessedErr
}
func (f *fakeEventStore) SaveSummary(_ context.Context, _ string, _ string, _ string, completedAt time.Time, _ float64, _ int, _ int) error {
	f.summaries++
	f.summaryCompletedAt = completedAt
	return f.saveSummaryErr
}
func (f *fakeEventStore) SaveProgress(context.Context, string, string, string, string, time.Time, float64, float64, int, int) error {
	f.progresses++
	return f.saveProgressErr
}
func (f *fakeEventStore) UpsertRecord(context.Context, string, string, string, string, float64, string, time.Time) error {
	f.upserts++
	return f.upsertErr
}
func (f *fakeEventStore) MarkProcessed(context.Context, string, string) error {
	f.marks++
	return f.markErr
}

type fakeCacheInvalidator struct {
	calls  int
	userID string
}

func (f *fakeCacheInvalidator) Invalidate(_ context.Context, userID string) {
	f.calls++
	f.userID = userID
}

const validWorkoutEvent = `{"event_id":"evt-10","event_type":"workout.completed","workout_id":"10","user_id":"1","title":"Leg day","completed_at":"2026-12-16T10:00:00Z","total_volume":500,"total_sets":2,"total_exercises":1,"exercises":[{"exercise_id":"3","exercise_name":"Squat","max_weight_kg":100,"volume":500,"total_reps":5,"sets":[{"weight_kg":100,"reps":5}]}]}`

func TestHandleProcessesEventAndInvalidatesCache(t *testing.T) {
	store := &fakeEventStore{}
	cache := &fakeCacheInvalidator{}
	c := &Consumer{store: store, cache: cache}
	if err := c.handle(context.Background(), []byte(validWorkoutEvent)); err != nil {
		t.Fatal(err)
	}
	if store.summaries != 1 || store.progresses != 1 || store.upserts != 2 || store.marks != 1 {
		t.Fatalf("store calls: %#v", store)
	}
	if cache.calls != 1 || cache.userID != "1" {
		t.Fatalf("cache invalidation: %#v", cache)
	}
}
func TestHandleSkipsMalformedAndUnsupportedEvents(t *testing.T) {
	c := &Consumer{store: &fakeEventStore{}, cache: &fakeCacheInvalidator{}}
	if err := c.handle(context.Background(), []byte("not-json")); err != nil {
		t.Fatalf("malformed event should be skipped: %v", err)
	}
	unsupported := []byte(`{"event_id":"x","event_type":"workout.started","workout_id":"1","user_id":"1"}`)
	if err := c.handle(context.Background(), unsupported); err != nil {
		t.Fatalf("unsupported event should be skipped: %v", err)
	}
}
func TestHandleSkipsAlreadyProcessedEvent(t *testing.T) {
	store := &fakeEventStore{processed: true}
	c := &Consumer{store: store, cache: &fakeCacheInvalidator{}}
	if err := c.handle(context.Background(), []byte(validWorkoutEvent)); err != nil {
		t.Fatal(err)
	}
	if store.summaries != 0 || store.marks != 0 {
		t.Fatalf("duplicate event was processed: %#v", store)
	}
}
func TestHandleReturnsPersistenceErrorsForRetry(t *testing.T) {
	tests := []struct {
		name  string
		store *fakeEventStore
	}{
		{"check processed", &fakeEventStore{isProcessedErr: errors.New("db")}},
		{"save summary", &fakeEventStore{saveSummaryErr: errors.New("db")}},
		{"save progress", &fakeEventStore{saveProgressErr: errors.New("db")}},
		{"upsert record", &fakeEventStore{upsertErr: errors.New("db")}},
		{"mark processed", &fakeEventStore{markErr: errors.New("db")}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := &Consumer{store: tc.store, cache: &fakeCacheInvalidator{}}
			if err := c.handle(context.Background(), []byte(validWorkoutEvent)); err == nil {
				t.Fatal("expected persistence error")
			}
		})
	}
}

func TestHandleProcessesMultipleExercises(t *testing.T) {
	raw := []byte(`{"event_id":"evt-many","event_type":"workout.completed","workout_id":"12","user_id":"2","title":"Workout","completed_at":"2026-12-16T10:00:00Z","exercises":[{"exercise_id":"1","exercise_name":"Squat","max_weight_kg":100,"volume":500,"total_reps":5,"sets":[{},{}]},{"exercise_id":"2","exercise_name":"Bench","max_weight_kg":80,"volume":400,"total_reps":5,"sets":[{}]}]}`)
	store := &fakeEventStore{}
	c := &Consumer{store: store, cache: &fakeCacheInvalidator{}}
	if err := c.handle(context.Background(), raw); err != nil {
		t.Fatal(err)
	}
	if store.summaries != 1 || store.progresses != 2 || store.upserts != 4 || store.marks != 1 {
		t.Fatalf("unexpected persistence calls: %+v", store)
	}
}

func TestNewConsumerAndClose(t *testing.T) {
	c := New([]string{"localhost:9092"}, "workout.events", "stats-tests", &fakeEventStore{}, &fakeCacheInvalidator{})
	if c.reader == nil {
		t.Fatal("reader was not initialized")
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

type fakeMessageReader struct {
	messages    []kafka.Message
	fetchErr    error
	commitErr   error
	fetchCalls  int
	commitCalls int
	closeCalls  int
	cancel      context.CancelFunc
}

func (f *fakeMessageReader) FetchMessage(context.Context) (kafka.Message, error) {
	f.fetchCalls++
	if f.cancel != nil && f.fetchCalls >= len(f.messages) {
		f.cancel()
	}
	if f.fetchCalls <= len(f.messages) {
		return f.messages[f.fetchCalls-1], nil
	}
	if f.cancel != nil {
		f.cancel()
	}
	return kafka.Message{}, f.fetchErr
}
func (f *fakeMessageReader) CommitMessages(context.Context, ...kafka.Message) error {
	f.commitCalls++
	return f.commitErr
}
func (f *fakeMessageReader) Close() error { f.closeCalls++; return nil }

func TestConsumerStartCommitsSuccessfullyHandledMessage(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	reader := &fakeMessageReader{messages: []kafka.Message{{Value: []byte(validWorkoutEvent)}}, cancel: cancel}
	store := &fakeEventStore{}
	c := &Consumer{reader: reader, store: store, cache: &fakeCacheInvalidator{}}
	c.Start(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for reader.commitCalls == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	if reader.commitCalls != 1 || store.marks != 1 {
		t.Fatalf("commits=%d marks=%d", reader.commitCalls, store.marks)
	}
}

func TestConsumerStartStopsAfterFetchErrorAndCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	reader := &fakeMessageReader{fetchErr: errors.New("broker unavailable"), cancel: cancel}
	c := &Consumer{reader: reader, store: &fakeEventStore{}, cache: &fakeCacheInvalidator{}}
	c.Start(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for reader.fetchCalls == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	deadline = time.Now().Add(2 * time.Second)
	for reader.fetchCalls == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if reader.fetchCalls == 0 {
		t.Fatal("FetchMessage was not called")
	}
}

func TestConsumerStartLeavesFailedMessageUncommitted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	reader := &fakeMessageReader{messages: []kafka.Message{{Value: []byte(validWorkoutEvent)}}}
	store := &fakeEventStore{saveSummaryErr: errors.New("database unavailable")}
	c := &Consumer{reader: reader, store: store, cache: &fakeCacheInvalidator{}}
	c.Start(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for store.summaries == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	if reader.commitCalls != 0 {
		t.Fatalf("failed message was committed %d times", reader.commitCalls)
	}
}

func TestConsumerCloseUsesInjectedReader(t *testing.T) {
	reader := &fakeMessageReader{}
	c := &Consumer{reader: reader}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if reader.closeCalls != 1 {
		t.Fatalf("close calls=%d", reader.closeCalls)
	}
}

func TestHandleUsesCurrentTimeWhenCompletedAtIsInvalid(t *testing.T) {
	store := &fakeEventStore{}
	cache := &fakeCacheInvalidator{}
	c := &Consumer{store: store, cache: cache}
	raw := []byte(`{"event_id":"evt-invalid-time","event_type":"workout.completed","workout_id":"w","user_id":"u","completed_at":"not-a-time"}`)
	before := time.Now().UTC().Add(-time.Second)
	if err := c.handle(context.Background(), raw); err != nil {
		t.Fatal(err)
	}
	after := time.Now().UTC().Add(time.Second)
	if store.summaries != 1 || store.marks != 1 || cache.calls != 1 {
		t.Fatalf("event was not fully processed: store=%+v cache=%+v", store, cache)
	}
	if store.summaryCompletedAt.Before(before) || store.summaryCompletedAt.After(after) {
		t.Fatalf("fallback timestamp %v is outside expected window [%v, %v]", store.summaryCompletedAt, before, after)
	}
}

func TestConsumerStartLogsCommitFailureAndContinues(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader := &fakeMessageReader{
		messages:  []kafka.Message{{Value: []byte(validWorkoutEvent)}},
		commitErr: errors.New("commit failed"),
		cancel:    cancel,
	}
	store := &fakeEventStore{}
	c := &Consumer{reader: reader, store: store, cache: &fakeCacheInvalidator{}}
	c.Start(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for reader.commitCalls == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if reader.commitCalls != 1 {
		t.Fatalf("commit calls=%d, want 1", reader.commitCalls)
	}
	if store.marks != 1 {
		t.Fatalf("event should be persisted before commit, marks=%d", store.marks)
	}
}
