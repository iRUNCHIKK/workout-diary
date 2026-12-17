package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")

type dbPool interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Close()
}

type Storage struct {
	pool dbPool
}

func New(ctx context.Context, dsn string) (*Storage, error) {
	var pool *pgxpool.Pool
	var err error
	for i := 0; i < 40; i++ {
		pool, err = pgxpool.New(ctx, dsn)
		if err == nil {
			if err = pool.Ping(ctx); err == nil {
				return &Storage{pool: pool}, nil
			}
			pool.Close()
		}
		time.Sleep(time.Second)
	}
	return nil, fmt.Errorf("db: %w", err)
}

func (s *Storage) Close() { s.pool.Close() }

func (s *Storage) IsProcessed(ctx context.Context, eventID string) (bool, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT 1 FROM processed_events WHERE event_id=$1`, eventID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *Storage) MarkProcessed(ctx context.Context, eventID string, eventType string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO processed_events (event_id,event_type) VALUES ($1,$2) ON CONFLICT DO NOTHING`, eventID, eventType)
	return err
}

func (s *Storage) SaveSummary(ctx context.Context, workoutID, userID, title string, completedAt time.Time, volume float64, sets, exercises int) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO workout_summaries (workout_id,user_id,title,completed_at,total_volume,total_sets,total_exercises)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (workout_id) DO UPDATE SET total_volume=$5, total_sets=$6, total_exercises=$7, title=$3, completed_at=$4`,
		workoutID, userID, title, completedAt, volume, sets, exercises)
	return err
}

func (s *Storage) SaveProgress(ctx context.Context, userID, exerciseID, exerciseName, workoutID string, completedAt time.Time, maxW, vol float64, reps, sets int) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO exercise_progress
		(user_id,exercise_id,exercise_name,workout_id,completed_at,max_weight_kg,exercise_volume,total_reps,total_sets)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (user_id,exercise_id,workout_id) DO UPDATE SET
			max_weight_kg=$6, exercise_volume=$7, total_reps=$8, total_sets=$9, exercise_name=$3, completed_at=$5`,
		userID, exerciseID, exerciseName, workoutID, completedAt, maxW, vol, reps, sets)
	return err
}

func (s *Storage) UpsertRecord(ctx context.Context, userID, exerciseID, exerciseName, recordType string, value float64, workoutID string, at time.Time) error {
	var existing float64
	err := s.pool.QueryRow(ctx, `SELECT value FROM personal_records WHERE user_id=$1 AND exercise_id=$2 AND record_type=$3`,
		userID, exerciseID, recordType).Scan(&existing)
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = s.pool.Exec(ctx, `INSERT INTO personal_records (user_id,exercise_id,exercise_name,record_type,value,workout_id,achieved_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`, userID, exerciseID, exerciseName, recordType, value, workoutID, at)
		return err
	}
	if err != nil {
		return err
	}
	if value > existing {
		_, err = s.pool.Exec(ctx, `UPDATE personal_records SET value=$4, workout_id=$5, achieved_at=$6, exercise_name=$7
			WHERE user_id=$1 AND exercise_id=$2 AND record_type=$3`,
			userID, exerciseID, recordType, value, workoutID, at, exerciseName)
	}
	return err
}

type Overview struct {
	UserID               string     `json:"user_id"`
	TotalWorkouts        int        `json:"total_workouts"`
	TotalSets            int        `json:"total_sets"`
	TotalVolume          float64    `json:"total_volume"`
	PersonalRecordsCount int        `json:"personal_records_count"`
	LastWorkoutAt        *time.Time `json:"last_workout_at,omitempty"`
}

func (s *Storage) GetOverview(ctx context.Context, userID string) (*Overview, error) {
	o := &Overview{UserID: userID}
	// Явные ::int / ::float8 — иначе pgx не сможет просканировать bigint SUM/COUNT в int
	var lastWorkoutAt pgtype.Timestamptz
	err := s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*)::int,
			COALESCE(SUM(total_sets), 0)::int,
			COALESCE(SUM(total_volume), 0)::float8,
			MAX(completed_at)
		FROM workout_summaries WHERE user_id=$1`, userID).
		Scan(&o.TotalWorkouts, &o.TotalSets, &o.TotalVolume, &lastWorkoutAt)
	if err != nil {
		return nil, fmt.Errorf("overview summaries: %w", err)
	}
	if lastWorkoutAt.Valid {
		last := lastWorkoutAt.Time
		o.LastWorkoutAt = &last
	}
	err = s.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM personal_records WHERE user_id=$1`, userID).
		Scan(&o.PersonalRecordsCount)
	if err != nil {
		return nil, fmt.Errorf("overview records count: %w", err)
	}
	return o, nil
}

type Record struct {
	ExerciseID   string    `json:"exercise_id"`
	ExerciseName string    `json:"exercise_name"`
	RecordType   string    `json:"record_type"`
	Value        float64   `json:"value"`
	WorkoutID    string    `json:"workout_id"`
	AchievedAt   time.Time `json:"achieved_at"`
}

func (s *Storage) GetRecords(ctx context.Context, userID string) ([]Record, error) {
	rows, err := s.pool.Query(ctx, `SELECT exercise_id,exercise_name,record_type,value,workout_id,achieved_at
		FROM personal_records WHERE user_id=$1 ORDER BY exercise_name, record_type`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]Record, 0)
	for rows.Next() {
		var r Record
		if err := rows.Scan(&r.ExerciseID, &r.ExerciseName, &r.RecordType, &r.Value, &r.WorkoutID, &r.AchievedAt); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

type Summary struct {
	WorkoutID      string    `json:"workout_id"`
	UserID         string    `json:"user_id"`
	Title          string    `json:"title"`
	CompletedAt    time.Time `json:"completed_at"`
	TotalVolume    float64   `json:"total_volume"`
	TotalSets      int       `json:"total_sets"`
	TotalExercises int       `json:"total_exercises"`
}

func (s *Storage) GetHistory(ctx context.Context, userID string) ([]Summary, error) {
	rows, err := s.pool.Query(ctx, `SELECT workout_id,user_id,title,completed_at,total_volume,total_sets,total_exercises
		FROM workout_summaries WHERE user_id=$1 ORDER BY completed_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]Summary, 0)
	for rows.Next() {
		var x Summary
		if err := rows.Scan(&x.WorkoutID, &x.UserID, &x.Title, &x.CompletedAt, &x.TotalVolume, &x.TotalSets, &x.TotalExercises); err != nil {
			return nil, err
		}
		list = append(list, x)
	}
	return list, rows.Err()
}

type ProgressPoint struct {
	WorkoutID      string    `json:"workout_id"`
	CompletedAt    time.Time `json:"completed_at"`
	MaxWeightKg    float64   `json:"max_weight_kg"`
	ExerciseVolume float64   `json:"exercise_volume"`
	TotalReps      int       `json:"total_reps"`
	TotalSets      int       `json:"total_sets"`
}

func (s *Storage) GetProgress(ctx context.Context, userID, exerciseID string) ([]ProgressPoint, string, error) {
	rows, err := s.pool.Query(ctx, `SELECT workout_id,completed_at,max_weight_kg,exercise_volume,total_reps,total_sets,exercise_name
		FROM exercise_progress WHERE user_id=$1 AND exercise_id=$2 ORDER BY completed_at`, userID, exerciseID)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	list := make([]ProgressPoint, 0)
	var name string
	for rows.Next() {
		var p ProgressPoint
		if err := rows.Scan(&p.WorkoutID, &p.CompletedAt, &p.MaxWeightKg, &p.ExerciseVolume, &p.TotalReps, &p.TotalSets, &name); err != nil {
			return nil, "", err
		}
		list = append(list, p)
	}
	return list, name, rows.Err()
}
