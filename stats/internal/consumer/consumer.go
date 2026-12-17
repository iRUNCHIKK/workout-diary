package consumer

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/segmentio/kafka-go"
)

type EventStore interface {
	IsProcessed(context.Context, string) (bool, error)
	SaveSummary(context.Context, string, string, string, time.Time, float64, int, int) error
	SaveProgress(context.Context, string, string, string, string, time.Time, float64, float64, int, int) error
	UpsertRecord(context.Context, string, string, string, string, float64, string, time.Time) error
	MarkProcessed(context.Context, string, string) error
}

type CacheInvalidator interface{ Invalidate(context.Context, string) }

type messageReader interface {
	FetchMessage(context.Context) (kafka.Message, error)
	CommitMessages(context.Context, ...kafka.Message) error
	Close() error
}

type Consumer struct {
	reader messageReader
	store  EventStore
	cache  CacheInvalidator
}

func New(brokers []string, topic, group string, store EventStore, cache CacheInvalidator) *Consumer {
	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokers,
		Topic:          topic,
		GroupID:        group,
		MinBytes:       1,
		MaxBytes:       10e6,
		CommitInterval: 0,
		StartOffset:    kafka.FirstOffset,
		MaxWait:        3 * time.Second,
	})
	return &Consumer{reader: r, store: store, cache: cache}
}

func (c *Consumer) Start(ctx context.Context) {
	go func() {
		log.Printf("kafka consumer loop started")
		for {
			if ctx.Err() != nil {
				return
			}
			msg, err := c.reader.FetchMessage(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				log.Printf("kafka fetch: %v", err)
				time.Sleep(2 * time.Second)
				continue
			}
			log.Printf("kafka message offset=%d len=%d", msg.Offset, len(msg.Value))
			if err := c.handle(ctx, msg.Value); err != nil {
				log.Printf("handle event: %v", err)
				// не коммитим — повтор
				time.Sleep(time.Second)
				continue
			}
			if err := c.reader.CommitMessages(ctx, msg); err != nil {
				log.Printf("commit: %v", err)
			}
		}
	}()
}

func (c *Consumer) Close() error { return c.reader.Close() }

type eventPayload struct {
	EventID        string  `json:"event_id"`
	EventType      string  `json:"event_type"`
	WorkoutID      string  `json:"workout_id"`
	UserID         string  `json:"user_id"`
	Title          string  `json:"title"`
	CompletedAt    string  `json:"completed_at"`
	TotalVolume    float64 `json:"total_volume"`
	TotalSets      int     `json:"total_sets"`
	TotalExercises int     `json:"total_exercises"`
	Exercises      []struct {
		ExerciseID   string  `json:"exercise_id"`
		ExerciseName string  `json:"exercise_name"`
		MaxWeightKg  float64 `json:"max_weight_kg"`
		Volume       float64 `json:"volume"`
		TotalReps    int     `json:"total_reps"`
		Sets         []struct {
			WeightKg float64 `json:"weight_kg"`
			Reps     int     `json:"reps"`
		} `json:"sets"`
	} `json:"exercises"`
}

func decodeEvent(raw []byte) (eventPayload, error) {
	var p eventPayload
	err := json.Unmarshal(raw, &p)
	return p, err
}

func isProcessableEvent(p eventPayload) bool {
	return p.EventType == "workout.completed" && p.EventID != "" && p.WorkoutID != "" && p.UserID != ""
}

func (c *Consumer) handle(ctx context.Context, raw []byte) error {
	p, err := decodeEvent(raw)
	if err != nil {
		log.Printf("bad json, skip: %v body=%s", err, string(raw))
		return nil
	}
	if !isProcessableEvent(p) {
		log.Printf("skip invalid or unsupported event: type=%s id=%s workout=%s user=%s", p.EventType, p.EventID, p.WorkoutID, p.UserID)
		return nil
	}

	done, err := c.store.IsProcessed(ctx, p.EventID)
	if err != nil {
		return err
	}
	if done {
		log.Printf("event %s already processed", p.EventID)
		return nil
	}

	completedAt, err := time.Parse(time.RFC3339, p.CompletedAt)
	if err != nil {
		completedAt = time.Now().UTC()
	}

	if err := c.store.SaveSummary(ctx, p.WorkoutID, p.UserID, p.Title, completedAt, p.TotalVolume, p.TotalSets, p.TotalExercises); err != nil {
		return err
	}
	for _, ex := range p.Exercises {
		setsCount := len(ex.Sets)
		if err := c.store.SaveProgress(ctx, p.UserID, ex.ExerciseID, ex.ExerciseName, p.WorkoutID, completedAt, ex.MaxWeightKg, ex.Volume, ex.TotalReps, setsCount); err != nil {
			return err
		}
		if err := c.store.UpsertRecord(ctx, p.UserID, ex.ExerciseID, ex.ExerciseName, "max_weight", ex.MaxWeightKg, p.WorkoutID, completedAt); err != nil {
			return err
		}
		if err := c.store.UpsertRecord(ctx, p.UserID, ex.ExerciseID, ex.ExerciseName, "max_volume", ex.Volume, p.WorkoutID, completedAt); err != nil {
			return err
		}
	}
	if err := c.store.MarkProcessed(ctx, p.EventID, p.EventType); err != nil {
		return err
	}
	c.cache.Invalidate(ctx, p.UserID)
	log.Printf("processed workout.completed workout=%s user=%s volume=%.1f exercises=%d", p.WorkoutID, p.UserID, p.TotalVolume, len(p.Exercises))
	return nil
}
