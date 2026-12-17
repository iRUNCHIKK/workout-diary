package grpcserver

import (
	"context"
	"log"
	"net"
	"time"

	statsv1 "github.com/workout-diary/stats/api/proto"
	"github.com/workout-diary/stats/internal/storage"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
)

// DefaultUserID совпадает с HTTP API и workout (id = 1).
const DefaultUserID = "1"

type StatsStore interface {
	GetOverview(context.Context, string) (*storage.Overview, error)
	GetRecords(context.Context, string) ([]storage.Record, error)
	GetHistory(context.Context, string) ([]storage.Summary, error)
	GetProgress(context.Context, string, string) ([]storage.ProgressPoint, string, error)
}

type StatsCache interface {
	GetOverview(context.Context, string) (*storage.Overview, error)
	SetOverview(context.Context, string, *storage.Overview) error
	GetRecords(context.Context, string) ([]storage.Record, error)
	SetRecords(context.Context, string, []storage.Record) error
}

type Server struct {
	statsv1.UnimplementedStatsServiceServer
	store StatsStore
	cache StatsCache
}

func New(store StatsStore, cache StatsCache) *Server {
	return &Server{store: store, cache: cache}
}

func (s *Server) GetOverview(ctx context.Context, _ *statsv1.GetOverviewRequest) (*statsv1.OverviewResponse, error) {
	uid := DefaultUserID
	if o, err := s.cache.GetOverview(ctx, uid); err == nil && o != nil {
		return overviewToProto(o), nil
	}
	o, err := s.store.GetOverview(ctx, uid)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "overview: %v", err)
	}
	_ = s.cache.SetOverview(ctx, uid, o)
	return overviewToProto(o), nil
}

func (s *Server) GetRecords(ctx context.Context, _ *statsv1.GetRecordsRequest) (*statsv1.RecordsResponse, error) {
	uid := DefaultUserID
	if rec, err := s.cache.GetRecords(ctx, uid); err == nil && rec != nil {
		return recordsToProto(rec), nil
	}
	rec, err := s.store.GetRecords(ctx, uid)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "records: %v", err)
	}
	_ = s.cache.SetRecords(ctx, uid, rec)
	return recordsToProto(rec), nil
}

func (s *Server) GetHistory(ctx context.Context, _ *statsv1.GetHistoryRequest) (*statsv1.HistoryResponse, error) {
	list, err := s.store.GetHistory(ctx, DefaultUserID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "history: %v", err)
	}
	out := &statsv1.HistoryResponse{}
	for _, x := range list {
		out.Workouts = append(out.Workouts, &statsv1.WorkoutSummary{
			WorkoutId:      x.WorkoutID,
			UserId:         x.UserID,
			Title:          x.Title,
			CompletedAt:    x.CompletedAt.UTC().Format(time.RFC3339),
			TotalVolume:    x.TotalVolume,
			TotalSets:      int32(x.TotalSets),
			TotalExercises: int32(x.TotalExercises),
		})
	}
	return out, nil
}

func (s *Server) GetProgress(ctx context.Context, req *statsv1.GetProgressRequest) (*statsv1.ProgressResponse, error) {
	if req.GetExerciseId() == "" {
		return nil, status.Error(codes.InvalidArgument, "exercise_id required")
	}
	pts, name, err := s.store.GetProgress(ctx, DefaultUserID, req.GetExerciseId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "progress: %v", err)
	}
	out := &statsv1.ProgressResponse{
		ExerciseId:   req.GetExerciseId(),
		ExerciseName: name,
	}
	for _, p := range pts {
		out.Points = append(out.Points, &statsv1.ProgressPoint{
			WorkoutId:      p.WorkoutID,
			CompletedAt:    p.CompletedAt.UTC().Format(time.RFC3339),
			MaxWeightKg:    p.MaxWeightKg,
			ExerciseVolume: p.ExerciseVolume,
			TotalReps:      int32(p.TotalReps),
			TotalSets:      int32(p.TotalSets),
		})
	}
	return out, nil
}

func overviewToProto(o *storage.Overview) *statsv1.OverviewResponse {
	resp := &statsv1.OverviewResponse{
		UserId:               o.UserID,
		TotalWorkouts:        int32(o.TotalWorkouts),
		TotalSets:            int32(o.TotalSets),
		TotalVolume:          o.TotalVolume,
		PersonalRecordsCount: int32(o.PersonalRecordsCount),
	}
	if o.LastWorkoutAt != nil {
		resp.LastWorkoutAt = o.LastWorkoutAt.UTC().Format(time.RFC3339)
	}
	return resp
}

func recordsToProto(rec []storage.Record) *statsv1.RecordsResponse {
	out := &statsv1.RecordsResponse{}
	for _, r := range rec {
		out.Records = append(out.Records, &statsv1.PersonalRecord{
			ExerciseId:   r.ExerciseID,
			ExerciseName: r.ExerciseName,
			RecordType:   r.RecordType,
			Value:        r.Value,
			WorkoutId:    r.WorkoutID,
			AchievedAt:   r.AchievedAt.UTC().Format(time.RFC3339),
		})
	}
	return out
}

// ListenAndServe starts gRPC on addr (e.g. ":9083").
func ListenAndServe(ctx context.Context, addr string, store StatsStore, cache StatsCache) error {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	gs := grpc.NewServer()
	statsv1.RegisterStatsServiceServer(gs, New(store, cache))
	reflection.Register(gs) // удобно для grpcurl / postman
	log.Printf("stats gRPC on %s (reflection enabled)", addr)

	go func() {
		<-ctx.Done()
		gs.GracefulStop()
	}()

	return gs.Serve(lis)
}
