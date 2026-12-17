package main

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/workout-diary/stats/internal/consumer"
	"github.com/workout-diary/stats/internal/grpcserver"
	"github.com/workout-diary/stats/internal/storage"
)

func TestEnvReturnsDefaultWhenUnset(t *testing.T) {
	t.Setenv("STATS_TEST_ENV", "")
	if got := env("STATS_TEST_ENV", "fallback"); got != "fallback" {
		t.Fatalf("env() = %q, want fallback", got)
	}
}

func TestEnvReturnsConfiguredValue(t *testing.T) {
	t.Setenv("STATS_TEST_ENV", "configured")
	if got := env("STATS_TEST_ENV", "fallback"); got != "configured" {
		t.Fatalf("env() = %q, want configured", got)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	for _, key := range []string{"HTTP_PORT", "GRPC_PORT", "DB_USER", "DB_PASSWORD", "DB_HOST", "DB_PORT", "DB_NAME", "REDIS_ADDR", "KAFKA_BROKERS", "KAFKA_TOPIC", "KAFKA_GROUP"} {
		t.Setenv(key, "")
	}
	cfg := loadConfig()
	if cfg.httpPort != "8083" || cfg.grpcPort != "9083" || cfg.dsn != "postgres://stats:stats_secret@localhost:5432/stats?sslmode=disable" || cfg.redisAddr != "localhost:6379" || cfg.topic != "workout.events" || cfg.group != "stats-consumer-group" || len(cfg.brokers) != 1 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadConfigCustomValues(t *testing.T) {
	t.Setenv("HTTP_PORT", "8183")
	t.Setenv("GRPC_PORT", "9183")
	t.Setenv("DB_USER", "alice")
	t.Setenv("DB_PASSWORD", "secret")
	t.Setenv("DB_HOST", "db")
	t.Setenv("DB_PORT", "5544")
	t.Setenv("DB_NAME", "stats_test")
	t.Setenv("REDIS_ADDR", "redis:6380")
	t.Setenv("KAFKA_BROKERS", "kafka1:9092,kafka2:9092")
	t.Setenv("KAFKA_TOPIC", "events.v2")
	t.Setenv("KAFKA_GROUP", "group-v2")
	cfg := loadConfig()
	if cfg.httpPort != "8183" || cfg.grpcPort != "9183" || cfg.dsn != "postgres://alice:secret@db:5544/stats_test?sslmode=disable" || cfg.redisAddr != "redis:6380" || cfg.topic != "events.v2" || cfg.group != "group-v2" || len(cfg.brokers) != 2 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

type fakeStatsRunStore struct {
	consumer.EventStore
	closed bool
}

func (f *fakeStatsRunStore) Close() { f.closed = true }
func (f *fakeStatsRunStore) GetOverview(context.Context, string) (*storage.Overview, error) {
	return &storage.Overview{}, nil
}
func (f *fakeStatsRunStore) GetRecords(context.Context, string) ([]storage.Record, error) {
	return []storage.Record{}, nil
}
func (f *fakeStatsRunStore) GetHistory(context.Context, string) ([]storage.Summary, error) {
	return []storage.Summary{}, nil
}
func (f *fakeStatsRunStore) GetProgress(context.Context, string, string) ([]storage.ProgressPoint, string, error) {
	return []storage.ProgressPoint{}, "", nil
}

type fakeStatsRunCache struct {
	pingErr    error
	pingErrors []error
	pingCalls  int
	closed     bool
}

func (f *fakeStatsRunCache) Ping(context.Context) error {
	f.pingCalls++
	if len(f.pingErrors) >= f.pingCalls {
		return f.pingErrors[f.pingCalls-1]
	}
	return f.pingErr
}
func (f *fakeStatsRunCache) Invalidate(context.Context, string) {}
func (f *fakeStatsRunCache) GetOverview(context.Context, string) (*storage.Overview, error) {
	return nil, errors.New("cache miss")
}
func (f *fakeStatsRunCache) SetOverview(context.Context, string, *storage.Overview) error { return nil }
func (f *fakeStatsRunCache) GetRecords(context.Context, string) ([]storage.Record, error) {
	return nil, errors.New("cache miss")
}
func (f *fakeStatsRunCache) SetRecords(context.Context, string, []storage.Record) error { return nil }
func (f *fakeStatsRunCache) Close() error                                               { f.closed = true; return nil }

type fakeStatsRunConsumer struct{ started, closed bool }

func (f *fakeStatsRunConsumer) Start(context.Context) { f.started = true }
func (f *fakeStatsRunConsumer) Close() error          { f.closed = true; return nil }

func TestRunStartsServicesAndCleansUp(t *testing.T) {
	store := &fakeStatsRunStore{}
	cache := &fakeStatsRunCache{}
	cons := &fakeStatsRunConsumer{}
	grpcStarted := make(chan struct{})
	httpStarted := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	deps := appDependencies{
		newStore: func(context.Context, string) (appStore, error) { return store, nil },
		newCache: func(string) appCache { return cache },
		newConsumer: func([]string, string, string, consumer.EventStore, consumer.CacheInvalidator) appConsumer {
			return cons
		},
		listenGRPC: func(ctx context.Context, addr string, _ grpcserver.StatsStore, _ grpcserver.StatsCache) error {
			if addr != ":9183" {
				t.Errorf("gRPC addr=%q", addr)
			}
			close(grpcStarted)
			<-ctx.Done()
			return nil
		},
		listenHTTP: func(ctx context.Context, addr string, handler http.Handler) error {
			if addr != ":8183" || handler == nil {
				t.Errorf("unexpected HTTP setup: %q", addr)
			}
			close(httpStarted)
			<-ctx.Done()
			return nil
		},
		redisAttempts: 1,
	}
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, appConfig{httpPort: "8183", grpcPort: "9183", dsn: "test", redisAddr: "redis:6379", brokers: []string{"kafka:9092"}, topic: "events", group: "stats"}, deps)
	}()
	select {
	case <-grpcStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("gRPC listener was not started")
	}
	select {
	case <-httpStarted:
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
		t.Fatal("run did not stop")
	}
	if !store.closed || !cache.closed || !cons.started || !cons.closed {
		t.Fatalf("cleanup incomplete: store=%v cache=%v consumer=%+v", store.closed, cache.closed, cons)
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

func TestRunDisablesCacheWhenRedisUnavailable(t *testing.T) {
	store := &fakeStatsRunStore{}
	cache := &fakeStatsRunCache{pingErr: errors.New("redis unavailable")}
	cons := &fakeStatsRunConsumer{}
	started := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	deps := appDependencies{
		newStore: func(context.Context, string) (appStore, error) { return store, nil },
		newCache: func(string) appCache { return cache },
		newConsumer: func([]string, string, string, consumer.EventStore, consumer.CacheInvalidator) appConsumer {
			return cons
		},
		listenGRPC: func(ctx context.Context, _ string, _ grpcserver.StatsStore, _ grpcserver.StatsCache) error {
			<-ctx.Done()
			return nil
		},
		listenHTTP:    func(ctx context.Context, _ string, _ http.Handler) error { close(started); <-ctx.Done(); return nil },
		redisAttempts: 1,
	}
	done := make(chan error, 1)
	go func() { done <- run(ctx, appConfig{}, deps) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("HTTP listener was not started")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !cache.closed || !cons.closed {
		t.Fatalf("resources not closed: cache=%v consumer=%v", cache.closed, cons.closed)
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

func TestRunRetriesRedisAndContinuesWhenItBecomesAvailable(t *testing.T) {
	store := &fakeStatsRunStore{}
	cache := &fakeStatsRunCache{pingErrors: []error{errors.New("redis starting"), nil}}
	cons := &fakeStatsRunConsumer{}
	started := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	deps := appDependencies{
		newStore: func(context.Context, string) (appStore, error) { return store, nil },
		newCache: func(string) appCache { return cache },
		newConsumer: func([]string, string, string, consumer.EventStore, consumer.CacheInvalidator) appConsumer {
			return cons
		},
		listenGRPC: func(ctx context.Context, _ string, _ grpcserver.StatsStore, _ grpcserver.StatsCache) error {
			<-ctx.Done()
			return nil
		},
		listenHTTP:    func(ctx context.Context, _ string, _ http.Handler) error { close(started); <-ctx.Done(); return nil },
		redisAttempts: 3,
		retryDelay:    0,
	}
	done := make(chan error, 1)
	go func() { done <- run(ctx, appConfig{}, deps) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("HTTP listener did not start")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if cache.pingCalls != 2 {
		t.Fatalf("Ping calls=%d, want 2", cache.pingCalls)
	}
}

func TestRunNormalizesRedisAttemptsToAtLeastOne(t *testing.T) {
	store := &fakeStatsRunStore{}
	cache := &fakeStatsRunCache{pingErr: errors.New("redis unavailable")}
	cons := &fakeStatsRunConsumer{}
	started := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	deps := appDependencies{
		newStore: func(context.Context, string) (appStore, error) { return store, nil },
		newCache: func(string) appCache { return cache },
		newConsumer: func([]string, string, string, consumer.EventStore, consumer.CacheInvalidator) appConsumer {
			return cons
		},
		listenGRPC: func(ctx context.Context, _ string, _ grpcserver.StatsStore, _ grpcserver.StatsCache) error {
			<-ctx.Done()
			return nil
		},
		listenHTTP:    func(ctx context.Context, _ string, _ http.Handler) error { close(started); <-ctx.Done(); return nil },
		redisAttempts: 0,
		retryDelay:    0,
	}
	done := make(chan error, 1)
	go func() { done <- run(ctx, appConfig{}, deps) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("HTTP listener did not start")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if cache.pingCalls != 1 {
		t.Fatalf("Ping calls=%d, want 1", cache.pingCalls)
	}
}
