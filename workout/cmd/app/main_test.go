package main

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/workout-diary/workout/internal/api"
	statsv1 "github.com/workout-diary/workout/internal/clients/statsv1"
	"github.com/workout-diary/workout/internal/producer"
)

func TestEnvReturnsDefaultWhenUnset(t *testing.T) {
	t.Setenv("WORKOUT_TEST_ENV", "")
	if got := env("WORKOUT_TEST_ENV", "fallback"); got != "fallback" {
		t.Fatalf("env() = %q, want fallback", got)
	}
}

func TestEnvReturnsConfiguredValue(t *testing.T) {
	t.Setenv("WORKOUT_TEST_ENV", "configured")
	if got := env("WORKOUT_TEST_ENV", "fallback"); got != "configured" {
		t.Fatalf("env() = %q, want configured", got)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	for _, key := range []string{"HTTP_PORT", "DB_USER", "DB_PASSWORD", "DB_HOST", "DB_PORT", "DB_NAME", "KAFKA_BROKERS", "KAFKA_TOPIC", "STATS_GRPC_ADDR"} {
		t.Setenv(key, "")
	}
	cfg := loadConfig()
	if cfg.httpPort != "8082" || cfg.dsn != "postgres://workout:workout_secret@localhost:5432/workouts?sslmode=disable" || cfg.topic != "workout.events" || cfg.statsGRPCAddr != "localhost:9083" || len(cfg.brokers) != 1 || cfg.brokers[0] != "localhost:9092" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadConfigCustomValues(t *testing.T) {
	t.Setenv("HTTP_PORT", "8182")
	t.Setenv("DB_USER", "alice")
	t.Setenv("DB_PASSWORD", "secret")
	t.Setenv("DB_HOST", "db")
	t.Setenv("DB_PORT", "5544")
	t.Setenv("DB_NAME", "training")
	t.Setenv("KAFKA_BROKERS", "kafka1:9092,kafka2:9092")
	t.Setenv("KAFKA_TOPIC", "events.v2")
	t.Setenv("STATS_GRPC_ADDR", "stats:9083")
	cfg := loadConfig()
	if cfg.httpPort != "8182" || cfg.dsn != "postgres://alice:secret@db:5544/training?sslmode=disable" || cfg.topic != "events.v2" || cfg.statsGRPCAddr != "stats:9083" || len(cfg.brokers) != 2 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

type fakeRunStore struct {
	api.WorkoutStore
	producer.OutboxStore
	closed bool
}

func (f *fakeRunStore) Close() { f.closed = true }

type fakeRunPublisher struct{ started, stopped bool }

func (f *fakeRunPublisher) Start(context.Context)    { f.started = true }
func (f *fakeRunPublisher) Stop()                    { f.stopped = true }
func (f *fakeRunPublisher) FlushNow(context.Context) {}

type fakeRunStatsClient struct{ closed bool }

func (f *fakeRunStatsClient) GetOverview(context.Context) (*statsv1.OverviewResponse, error) {
	return &statsv1.OverviewResponse{}, nil
}
func (f *fakeRunStatsClient) Close() error { f.closed = true; return nil }

func TestRunStartsServicesAndCleansUp(t *testing.T) {
	store := &fakeRunStore{}
	pub := &fakeRunPublisher{}
	statsClient := &fakeRunStatsClient{}
	started := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	deps := appDependencies{
		newStore:       func(context.Context, string) (appStore, error) { return store, nil },
		newPublisher:   func(producer.OutboxStore, []string, string) appPublisher { return pub },
		newStatsClient: func(string) (appStatsClient, error) { return statsClient, nil },
		listenHTTP: func(ctx context.Context, addr string, handler http.Handler) error {
			if addr != ":8182" || handler == nil {
				t.Errorf("unexpected HTTP setup: addr=%q handler=%v", addr, handler)
			}
			close(started)
			<-ctx.Done()
			return nil
		},
	}
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, appConfig{httpPort: "8182", dsn: "test", brokers: []string{"kafka:9092"}, topic: "events", statsGRPCAddr: "stats:9083"}, deps)
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("HTTP listener was not started")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("run did not stop after context cancellation")
	}
	if !store.closed || !pub.started || !pub.stopped || !statsClient.closed {
		t.Fatalf("cleanup incomplete: store=%v publisher=%+v stats=%+v", store.closed, pub, statsClient)
	}
}

func TestRunReturnsStoreInitializationError(t *testing.T) {
	want := errors.New("database unavailable")
	deps := defaultDependencies()
	deps.newStore = func(context.Context, string) (appStore, error) { return nil, want }
	if err := run(context.Background(), appConfig{}, deps); !errors.Is(err, want) {
		t.Fatalf("run error=%v, want %v", err, want)
	}
}

func TestRunClosesResourcesWhenStatsClientInitializationFails(t *testing.T) {
	store := &fakeRunStore{}
	pub := &fakeRunPublisher{}
	want := errors.New("stats unavailable")
	deps := defaultDependencies()
	deps.newStore = func(context.Context, string) (appStore, error) { return store, nil }
	deps.newPublisher = func(producer.OutboxStore, []string, string) appPublisher { return pub }
	deps.newStatsClient = func(string) (appStatsClient, error) { return nil, want }
	if err := run(context.Background(), appConfig{}, deps); !errors.Is(err, want) {
		t.Fatalf("run error=%v, want %v", err, want)
	}
	if !store.closed || !pub.started || !pub.stopped {
		t.Fatalf("resources not cleaned up: store=%v publisher=%+v", store.closed, pub)
	}
}

func TestServeHTTPStopsOnContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- serveHTTP(ctx, "127.0.0.1:0", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serveHTTP returned %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("HTTP server did not stop")
	}
}

func TestServeHTTPReturnsListenError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := serveHTTP(ctx, "bad-address", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})); err == nil {
		t.Fatal("expected listen error")
	}
}
