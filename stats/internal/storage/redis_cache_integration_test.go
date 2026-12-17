package storage

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func TestCacheRedisOperations(t *testing.T) {
	server := miniredis.RunT(t)
	cache := NewCache(server.Addr())
	t.Cleanup(func() { _ = cache.Close() })
	ctx := context.Background()
	if err := cache.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	overview := &Overview{UserID: "u1", TotalWorkouts: 4, TotalSets: 12, TotalVolume: 950.5, PersonalRecordsCount: 2}
	if err := cache.SetOverview(ctx, "u1", overview); err != nil {
		t.Fatalf("SetOverview: %v", err)
	}
	gotOverview, err := cache.GetOverview(ctx, "u1")
	if err != nil || gotOverview.TotalWorkouts != 4 || gotOverview.TotalVolume != 950.5 {
		t.Fatalf("GetOverview: got=%+v err=%v", gotOverview, err)
	}

	records := []Record{{ExerciseID: "e1", ExerciseName: "Squat", RecordType: "weight", Value: 100, WorkoutID: "w1", AchievedAt: time.Now().UTC()}}
	if err := cache.SetRecords(ctx, "u1", records); err != nil {
		t.Fatalf("SetRecords: %v", err)
	}
	gotRecords, err := cache.GetRecords(ctx, "u1")
	if err != nil || len(gotRecords) != 1 || gotRecords[0].Value != 100 {
		t.Fatalf("GetRecords: got=%+v err=%v", gotRecords, err)
	}

	cache.Invalidate(ctx, "u1")
	if _, err := cache.GetOverview(ctx, "u1"); err == nil {
		t.Fatal("expected overview cache miss after invalidation")
	}
	if _, err := cache.GetRecords(ctx, "u1"); err == nil {
		t.Fatal("expected records cache miss after invalidation")
	}
}

func TestCacheRejectsInvalidJSON(t *testing.T) {
	server := miniredis.RunT(t)
	cache := NewCache(server.Addr())
	t.Cleanup(func() { _ = cache.Close() })
	server.Set(overviewCacheKey("u"), "not-json")
	if _, err := cache.GetOverview(context.Background(), "u"); err == nil {
		t.Fatal("expected invalid JSON error")
	}
	server.Set(recordsCacheKey("u"), "not-json")
	if _, err := cache.GetRecords(context.Background(), "u"); err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

// TestCacheRedisUnavailable verifies that cache methods propagate Redis errors
// and that invalidation remains best-effort when Redis is unavailable.
func TestCacheRedisUnavailable(t *testing.T) {
	server := miniredis.RunT(t)
	cache := NewCache(server.Addr())
	server.Close()
	defer func() { _ = cache.Close() }()

	ctx := context.Background()
	if err := cache.Ping(ctx); err == nil {
		t.Fatal("expected Ping error when Redis is unavailable")
	}
	if _, err := cache.GetOverview(ctx, "u"); err == nil {
		t.Fatal("expected GetOverview error when Redis is unavailable")
	}
	if err := cache.SetOverview(ctx, "u", &Overview{UserID: "u"}); err == nil {
		t.Fatal("expected SetOverview error when Redis is unavailable")
	}
	if _, err := cache.GetRecords(ctx, "u"); err == nil {
		t.Fatal("expected GetRecords error when Redis is unavailable")
	}
	if err := cache.SetRecords(ctx, "u", []Record{}); err == nil {
		t.Fatal("expected SetRecords error when Redis is unavailable")
	}
	// Invalidate deliberately ignores Redis errors and must not panic.
	cache.Invalidate(ctx, "u")
}
