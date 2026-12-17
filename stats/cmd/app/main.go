package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/workout-diary/stats/internal/api"
	"github.com/workout-diary/stats/internal/consumer"
	"github.com/workout-diary/stats/internal/grpcserver"
	"github.com/workout-diary/stats/internal/storage"
)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

type appConfig struct {
	httpPort  string
	grpcPort  string
	dsn       string
	redisAddr string
	brokers   []string
	topic     string
	group     string
}

func loadConfig() appConfig {
	return appConfig{
		httpPort: env("HTTP_PORT", "8083"), grpcPort: env("GRPC_PORT", "9083"),
		dsn:       "postgres://" + env("DB_USER", "stats") + ":" + env("DB_PASSWORD", "stats_secret") + "@" + env("DB_HOST", "localhost") + ":" + env("DB_PORT", "5432") + "/" + env("DB_NAME", "stats") + "?sslmode=disable",
		redisAddr: env("REDIS_ADDR", "localhost:6379"), brokers: strings.Split(env("KAFKA_BROKERS", "localhost:9092"), ","),
		topic: env("KAFKA_TOPIC", "workout.events"), group: env("KAFKA_GROUP", "stats-consumer-group"),
	}
}

type appStore interface {
	consumer.EventStore
	grpcserver.StatsStore
	api.StatsStore
	Close()
}
type appCache interface {
	consumer.CacheInvalidator
	grpcserver.StatsCache
	api.StatsCache
	Ping(context.Context) error
	Close() error
}
type appConsumer interface {
	Start(context.Context)
	Close() error
}
type appDependencies struct {
	newStore      func(context.Context, string) (appStore, error)
	newCache      func(string) appCache
	newConsumer   func([]string, string, string, consumer.EventStore, consumer.CacheInvalidator) appConsumer
	listenGRPC    func(context.Context, string, grpcserver.StatsStore, grpcserver.StatsCache) error
	listenHTTP    func(context.Context, string, http.Handler) error
	redisAttempts int
	retryDelay    time.Duration
}

func defaultDependencies() appDependencies {
	return appDependencies{
		newStore: func(ctx context.Context, dsn string) (appStore, error) { return storage.New(ctx, dsn) },
		newCache: func(addr string) appCache { return storage.NewCache(addr) },
		newConsumer: func(b []string, topic, group string, s consumer.EventStore, c consumer.CacheInvalidator) appConsumer {
			return consumer.New(b, topic, group, s, c)
		},
		listenGRPC:    grpcserver.ListenAndServe,
		listenHTTP:    serveHTTP,
		redisAttempts: 30, retryDelay: time.Second,
	}
}

func serveHTTP(ctx context.Context, addr string, handler http.Handler) error {
	srv := &http.Server{Addr: addr, Handler: handler, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second}
	go func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sh)
	}()
	err := srv.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func run(ctx context.Context, cfg appConfig, deps appDependencies) error {
	store, err := deps.newStore(ctx, cfg.dsn)
	if err != nil {
		return err
	}
	defer store.Close()

	cache := deps.newCache(cfg.redisAddr)
	defer cache.Close()
	attempts := deps.redisAttempts
	if attempts < 1 {
		attempts = 1
	}
	redisOK := false
	for i := 0; i < attempts; i++ {
		if err := cache.Ping(ctx); err == nil {
			redisOK = true
			break
		}
		if i+1 < attempts && deps.retryDelay > 0 {
			time.Sleep(deps.retryDelay)
		}
	}
	if redisOK {
		log.Printf("stats redis ok (%s)", cfg.redisAddr)
	} else {
		log.Printf("stats redis unavailable at %s — cache disabled", cfg.redisAddr)
	}

	cons := deps.newConsumer(cfg.brokers, cfg.topic, cfg.group, store, cache)
	cons.Start(ctx)
	defer cons.Close()
	log.Printf("stats kafka consumer started topic=%s group=%s", cfg.topic, cfg.group)

	go func() {
		if err := deps.listenGRPC(ctx, ":"+cfg.grpcPort, store, cache); err != nil && ctx.Err() == nil {
			log.Printf("grpc server stopped: %v", err)
		}
	}()
	srv := api.New(store, cache)
	go func() {
		if err := deps.listenHTTP(ctx, ":"+cfg.httpPort, srv.Handler()); err != nil && ctx.Err() == nil {
			log.Printf("http server stopped: %v", err)
		}
	}()
	<-ctx.Done()
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, loadConfig(), defaultDependencies()); err != nil {
		log.Fatalf("stats startup: %v", err)
	}
}
