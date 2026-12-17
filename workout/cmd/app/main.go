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

	"github.com/workout-diary/workout/internal/api"
	"github.com/workout-diary/workout/internal/grpcclient"
	"github.com/workout-diary/workout/internal/producer"
	"github.com/workout-diary/workout/internal/storage"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

type appConfig struct {
	httpPort, dsn        string
	brokers              []string
	topic, statsGRPCAddr string
}

func loadConfig() appConfig {
	return appConfig{
		httpPort: env("HTTP_PORT", "8082"),
		dsn:      "postgres://" + env("DB_USER", "workout") + ":" + env("DB_PASSWORD", "workout_secret") + "@" + env("DB_HOST", "localhost") + ":" + env("DB_PORT", "5432") + "/" + env("DB_NAME", "workouts") + "?sslmode=disable",
		brokers:  strings.Split(env("KAFKA_BROKERS", "localhost:9092"), ","), topic: env("KAFKA_TOPIC", "workout.events"), statsGRPCAddr: env("STATS_GRPC_ADDR", "localhost:9083"),
	}
}

type appStore interface {
	api.WorkoutStore
	producer.OutboxStore
	Close()
}
type appPublisher interface {
	Start(context.Context)
	Stop()
	FlushNow(context.Context)
}
type appStatsClient interface {
	api.StatsOverviewClient
	Close() error
}
type appDependencies struct {
	newStore       func(context.Context, string) (appStore, error)
	newPublisher   func(producer.OutboxStore, []string, string) appPublisher
	newStatsClient func(string) (appStatsClient, error)
	listenHTTP     func(context.Context, string, http.Handler) error
}

func defaultDependencies() appDependencies {
	return appDependencies{
		newStore:       func(ctx context.Context, dsn string) (appStore, error) { return storage.New(ctx, dsn) },
		newPublisher:   func(s producer.OutboxStore, b []string, topic string) appPublisher { return producer.New(s, b, topic) },
		newStatsClient: func(addr string) (appStatsClient, error) { return grpcclient.NewStatsClient(addr) },
		listenHTTP:     serveHTTP,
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

	pub := deps.newPublisher(store, cfg.brokers, cfg.topic)
	pub.Start(ctx)
	defer pub.Stop()

	statsClient, err := deps.newStatsClient(cfg.statsGRPCAddr)
	if err != nil {
		return err
	}
	defer statsClient.Close()
	log.Printf("workout connected to stats gRPC target=%s", cfg.statsGRPCAddr)

	srv := api.NewServer(store, pub, statsClient)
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
		log.Fatalf("workout startup: %v", err)
	}
}
