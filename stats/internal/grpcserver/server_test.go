package grpcserver

import (
	"context"
	"errors"
	"testing"
	"time"

	statsv1 "github.com/workout-diary/stats/api/proto"
	"github.com/workout-diary/stats/internal/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestOverviewToProto(t *testing.T) {
	o := &storage.Overview{UserID: "1", TotalWorkouts: 3, TotalSets: 12, TotalVolume: 540.5, PersonalRecordsCount: 2}
	got := overviewToProto(o)
	if got.GetUserId() != "1" || got.GetTotalWorkouts() != 3 || got.GetTotalSets() != 12 || got.GetTotalVolume() != 540.5 || got.GetPersonalRecordsCount() != 2 {
		t.Fatalf("unexpected overview response: %#v", got)
	}
	if got.GetLastWorkoutAt() != "" {
		t.Fatalf("last workout should be empty when unknown, got %q", got.GetLastWorkoutAt())
	}
}

func TestRecordsToProto(t *testing.T) {
	got := recordsToProto([]storage.Record{{ExerciseID: "2", ExerciseName: "Squat", RecordType: "max_weight", Value: 100, WorkoutID: "9"}})
	if len(got.GetRecords()) != 1 {
		t.Fatalf("records count = %d", len(got.GetRecords()))
	}
	record := got.GetRecords()[0]
	if record.GetExerciseName() != "Squat" || record.GetValue() != 100 || record.GetWorkoutId() != "9" {
		t.Fatalf("unexpected record: %#v", record)
	}
}

func TestGetProgressRequiresExerciseID(t *testing.T) {
	server := New(nil, nil)
	_, err := server.GetProgress(context.Background(), &statsv1.GetProgressRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("status code = %v, want InvalidArgument (err=%v)", status.Code(err), err)
	}
}

type grpcStoreFake struct {
	overview *storage.Overview
	records  []storage.Record
	history  []storage.Summary
	points   []storage.ProgressPoint
	name     string
	err      error
}

func (f *grpcStoreFake) GetOverview(context.Context, string) (*storage.Overview, error) {
	return f.overview, f.err
}
func (f *grpcStoreFake) GetRecords(context.Context, string) ([]storage.Record, error) {
	return f.records, f.err
}
func (f *grpcStoreFake) GetHistory(context.Context, string) ([]storage.Summary, error) {
	return f.history, f.err
}
func (f *grpcStoreFake) GetProgress(context.Context, string, string) ([]storage.ProgressPoint, string, error) {
	return f.points, f.name, f.err
}

type grpcCacheFake struct {
	overview                  *storage.Overview
	records                   []storage.Record
	miss                      error
	overviewSets, recordsSets int
}

func (f *grpcCacheFake) GetOverview(context.Context, string) (*storage.Overview, error) {
	if f.overview == nil {
		return nil, f.miss
	}
	return f.overview, nil
}
func (f *grpcCacheFake) SetOverview(_ context.Context, _ string, o *storage.Overview) error {
	f.overviewSets++
	f.overview = o
	return nil
}
func (f *grpcCacheFake) GetRecords(context.Context, string) ([]storage.Record, error) {
	if f.records == nil {
		return nil, f.miss
	}
	return f.records, nil
}
func (f *grpcCacheFake) SetRecords(_ context.Context, _ string, r []storage.Record) error {
	f.recordsSets++
	f.records = r
	return nil
}

func TestGetOverviewLoadsAndCaches(t *testing.T) {
	store := &grpcStoreFake{overview: &storage.Overview{UserID: "1", TotalWorkouts: 4}}
	cache := &grpcCacheFake{miss: errors.New("cache miss")}
	got, err := New(store, cache).GetOverview(context.Background(), &statsv1.GetOverviewRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetTotalWorkouts() != 4 || cache.overviewSets != 1 {
		t.Fatalf("response=%v cache sets=%d", got, cache.overviewSets)
	}
}
func TestGetOverviewReturnsInternalOnStorageError(t *testing.T) {
	_, err := New(&grpcStoreFake{err: errors.New("db")}, &grpcCacheFake{miss: errors.New("miss")}).GetOverview(context.Background(), &statsv1.GetOverviewRequest{})
	if status.Code(err) != codes.Internal {
		t.Fatalf("code=%v err=%v", status.Code(err), err)
	}
}
func TestGetRecordsLoadsAndCaches(t *testing.T) {
	store := &grpcStoreFake{records: []storage.Record{{ExerciseID: "2", ExerciseName: "Squat", Value: 80}}}
	cache := &grpcCacheFake{miss: errors.New("miss")}
	got, err := New(store, cache).GetRecords(context.Background(), &statsv1.GetRecordsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.GetRecords()) != 1 || cache.recordsSets != 1 {
		t.Fatalf("response=%v cache sets=%d", got, cache.recordsSets)
	}
}
func TestGetRecordsReturnsInternalOnStorageError(t *testing.T) {
	_, err := New(&grpcStoreFake{err: errors.New("db")}, &grpcCacheFake{miss: errors.New("miss")}).GetRecords(context.Background(), &statsv1.GetRecordsRequest{})
	if status.Code(err) != codes.Internal {
		t.Fatalf("code=%v", status.Code(err))
	}
}
func TestGetHistoryMapsRows(t *testing.T) {
	at := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	got, err := New(&grpcStoreFake{history: []storage.Summary{{WorkoutID: "5", UserID: "1", Title: "Legs", CompletedAt: at, TotalVolume: 300, TotalSets: 4, TotalExercises: 2}}}, nil).GetHistory(context.Background(), &statsv1.GetHistoryRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.GetWorkouts()) != 1 || got.GetWorkouts()[0].GetWorkoutId() != "5" || got.GetWorkouts()[0].GetTotalSets() != 4 {
		t.Fatalf("response=%v", got)
	}
}
func TestGetHistoryReturnsInternalOnError(t *testing.T) {
	_, err := New(&grpcStoreFake{err: errors.New("db")}, nil).GetHistory(context.Background(), &statsv1.GetHistoryRequest{})
	if status.Code(err) != codes.Internal {
		t.Fatalf("code=%v", status.Code(err))
	}
}
func TestGetProgressMapsPoints(t *testing.T) {
	at := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	got, err := New(&grpcStoreFake{points: []storage.ProgressPoint{{WorkoutID: "7", CompletedAt: at, MaxWeightKg: 90, ExerciseVolume: 450, TotalReps: 5, TotalSets: 2}}, name: "Squat"}, nil).GetProgress(context.Background(), &statsv1.GetProgressRequest{ExerciseId: "3"})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetExerciseName() != "Squat" || len(got.GetPoints()) != 1 || got.GetPoints()[0].GetMaxWeightKg() != 90 {
		t.Fatalf("response=%v", got)
	}
}
func TestGetProgressReturnsInternalOnError(t *testing.T) {
	_, err := New(&grpcStoreFake{err: errors.New("db")}, nil).GetProgress(context.Background(), &statsv1.GetProgressRequest{ExerciseId: "3"})
	if status.Code(err) != codes.Internal {
		t.Fatalf("code=%v", status.Code(err))
	}
}

func TestGetOverviewUsesCacheHit(t *testing.T) {
	cached := &storage.Overview{UserID: "1", TotalWorkouts: 9, LastWorkoutAt: func() *time.Time { x := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC); return &x }()}
	cache := &grpcCacheFake{overview: cached}
	got, err := New(&grpcStoreFake{}, cache).GetOverview(context.Background(), &statsv1.GetOverviewRequest{})
	if err != nil || got.GetTotalWorkouts() != 9 || got.GetLastWorkoutAt() == "" {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if cache.overviewSets != 0 {
		t.Fatalf("cache should not be rewritten on hit: %d", cache.overviewSets)
	}
}

func TestGetRecordsUsesCacheHit(t *testing.T) {
	cache := &grpcCacheFake{records: []storage.Record{{ExerciseID: "e", ExerciseName: "Squat", RecordType: "weight", Value: 100, WorkoutID: "w", AchievedAt: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)}}}
	got, err := New(&grpcStoreFake{}, cache).GetRecords(context.Background(), &statsv1.GetRecordsRequest{})
	if err != nil || len(got.GetRecords()) != 1 || got.GetRecords()[0].GetAchievedAt() == "" {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if cache.recordsSets != 0 {
		t.Fatalf("cache should not be rewritten on hit: %d", cache.recordsSets)
	}
}

func TestGetProgressReturnsEmptyResult(t *testing.T) {
	got, err := New(&grpcStoreFake{name: "Deadlift"}, nil).GetProgress(context.Background(), &statsv1.GetProgressRequest{ExerciseId: "ex"})
	if err != nil || got.GetExerciseName() != "Deadlift" || len(got.GetPoints()) != 0 {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

func TestListenAndServeStopsOnContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- ListenAndServe(ctx, "127.0.0.1:0", &grpcStoreFake{}, &grpcCacheFake{}) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("ListenAndServe returned %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("gRPC server did not stop")
	}
}

func TestListenAndServeReturnsListenError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := ListenAndServe(ctx, "bad-address", &grpcStoreFake{}, &grpcCacheFake{}); err == nil {
		t.Fatal("expected listen error")
	}
}
