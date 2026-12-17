package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/workout-diary/workout/internal/models"
)

var ErrNotFound = errors.New("not found")

type dbPool interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Begin(context.Context) (pgx.Tx, error)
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
	return nil, fmt.Errorf("db connect: %w", err)
}

func (s *Storage) Close() { s.pool.Close() }

func (s *Storage) ListExercises(ctx context.Context) ([]models.Exercise, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,name,muscle_group,description,created_at FROM exercises ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.Exercise
	for rows.Next() {
		var e models.Exercise
		if err := rows.Scan(&e.ID, &e.Name, &e.MuscleGroup, &e.Description, &e.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, nil
}

func (s *Storage) CreateExercise(ctx context.Context, name, group, desc string) (*models.Exercise, error) {
	e := &models.Exercise{Name: name, MuscleGroup: group, Description: desc, CreatedAt: time.Now().UTC()}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO exercises (name,muscle_group,description,created_at) VALUES ($1,$2,$3,$4) RETURNING id`,
		e.Name, e.MuscleGroup, e.Description, e.CreatedAt).Scan(&e.ID)
	return e, err
}

func (s *Storage) CreateWorkout(ctx context.Context, userID int64, title, desc string, date time.Time) (*models.Workout, error) {
	w := &models.Workout{
		UserID: userID, Title: title, Description: desc, Status: "draft",
		Date: date, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO workouts (user_id,title,description,status,date,created_at,updated_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
		w.UserID, w.Title, w.Description, w.Status, w.Date, w.CreatedAt, w.UpdatedAt).Scan(&w.ID)
	return w, err
}

func (s *Storage) GetWorkout(ctx context.Context, id int64) (*models.Workout, error) {
	w := &models.Workout{}
	err := s.pool.QueryRow(ctx, `SELECT id,user_id,title,description,status,date,created_at,updated_at,completed_at
		FROM workouts WHERE id=$1`, id).
		Scan(&w.ID, &w.UserID, &w.Title, &w.Description, &w.Status, &w.Date, &w.CreatedAt, &w.UpdatedAt, &w.CompletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	weRows, err := s.pool.Query(ctx, `
		SELECT we.id, we.workout_id, we.exercise_id, e.name, e.muscle_group, we.position
		FROM workout_exercises we JOIN exercises e ON e.id=we.exercise_id
		WHERE we.workout_id=$1 ORDER BY we.position, we.id`, id)
	if err != nil {
		return nil, err
	}
	defer weRows.Close()
	for weRows.Next() {
		var we models.WorkoutExercise
		if err := weRows.Scan(&we.ID, &we.WorkoutID, &we.ExerciseID, &we.ExerciseName, &we.MuscleGroup, &we.Position); err != nil {
			return nil, err
		}
		setRows, err := s.pool.Query(ctx, `SELECT id,workout_exercise_id,set_number,weight_kg,reps,comment,created_at
			FROM sets WHERE workout_exercise_id=$1 ORDER BY set_number, id`, we.ID)
		if err != nil {
			return nil, err
		}
		for setRows.Next() {
			var st models.Set
			if err := setRows.Scan(&st.ID, &st.WorkoutExerciseID, &st.SetNumber, &st.WeightKg, &st.Reps, &st.Comment, &st.CreatedAt); err != nil {
				setRows.Close()
				return nil, err
			}
			we.Sets = append(we.Sets, st)
		}
		setRows.Close()
		w.Exercises = append(w.Exercises, we)
	}
	w.CalcVolume()
	return w, nil
}

func (s *Storage) ListWorkouts(ctx context.Context, userID int64) ([]models.Workout, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,user_id,title,description,status,date,created_at,updated_at,completed_at
		FROM workouts WHERE user_id=$1 ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.Workout
	for rows.Next() {
		var w models.Workout
		if err := rows.Scan(&w.ID, &w.UserID, &w.Title, &w.Description, &w.Status, &w.Date, &w.CreatedAt, &w.UpdatedAt, &w.CompletedAt); err != nil {
			return nil, err
		}
		list = append(list, w)
	}
	if list == nil {
		list = []models.Workout{}
	}
	return list, nil
}

func (s *Storage) DeleteWorkout(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM workouts WHERE id=$1`, id)
	return err
}

func (s *Storage) AddExercise(ctx context.Context, workoutID, exerciseID int64, pos int) (*models.WorkoutExercise, error) {
	we := &models.WorkoutExercise{WorkoutID: workoutID, ExerciseID: exerciseID, Position: pos}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO workout_exercises (workout_id,exercise_id,position) VALUES ($1,$2,$3) RETURNING id`,
		we.WorkoutID, we.ExerciseID, we.Position).Scan(&we.ID)
	if err != nil {
		return nil, err
	}
	_ = s.pool.QueryRow(ctx, `SELECT name,muscle_group FROM exercises WHERE id=$1`, exerciseID).
		Scan(&we.ExerciseName, &we.MuscleGroup)
	return we, nil
}

func (s *Storage) AddSet(ctx context.Context, weID int64, num int, weight float64, reps int, comment string) (*models.Set, error) {
	st := &models.Set{
		WorkoutExerciseID: weID, SetNumber: num, WeightKg: weight, Reps: reps, Comment: comment, CreatedAt: time.Now().UTC(),
	}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO sets (workout_exercise_id,set_number,weight_kg,reps,comment,created_at)
		 VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
		st.WorkoutExerciseID, st.SetNumber, st.WeightKg, st.Reps, st.Comment, st.CreatedAt).Scan(&st.ID)
	return st, err
}

func (s *Storage) CompleteWorkoutWithOutbox(ctx context.Context, id, userID int64) (*models.Workout, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	w, err := s.GetWorkout(ctx, id)
	if err != nil {
		return nil, err
	}
	if w.UserID != userID {
		return nil, ErrNotFound
	}
	if w.Status == "completed" {
		return nil, errors.New("already completed")
	}
	if len(w.Exercises) == 0 {
		return nil, errors.New("no exercises")
	}
	now := time.Now().UTC()
	w.Status = "completed"
	w.CompletedAt = &now
	w.UpdatedAt = now
	w.CalcVolume()

	_, err = tx.Exec(ctx, `UPDATE workouts SET status='completed', completed_at=$2, updated_at=$2 WHERE id=$1`, id, now)
	if err != nil {
		return nil, err
	}

	payload := buildPayload(w)
	raw, _ := json.Marshal(payload)
	eventID := payload["event_id"].(string)
	_, err = tx.Exec(ctx, `INSERT INTO outbox_events (event_id,event_type,payload,created_at)
		VALUES ($1,$2,$3,$4)`, eventID, "workout.completed", raw, now)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return w, nil
}

func buildPayload(w *models.Workout) map[string]interface{} {
	exs := make([]map[string]interface{}, 0)
	totalSets := 0
	for _, e := range w.Exercises {
		sets := make([]map[string]interface{}, 0)
		reps := 0
		for _, s := range e.Sets {
			sets = append(sets, map[string]interface{}{"set_number": s.SetNumber, "weight_kg": s.WeightKg, "reps": s.Reps})
			reps += s.Reps
			totalSets++
		}
		exs = append(exs, map[string]interface{}{
			"exercise_id": fmt.Sprintf("%d", e.ExerciseID), "exercise_name": e.ExerciseName,
			"max_weight_kg": e.MaxWeight(), "volume": e.TotalVolume(), "total_reps": reps, "sets": sets,
		})
	}
	completed := time.Now().UTC()
	if w.CompletedAt != nil {
		completed = *w.CompletedAt
	}
	return map[string]interface{}{
		"event_id": uuid.New().String(), "event_type": "workout.completed", "event_version": 1,
		"occurred_at": time.Now().UTC().Format(time.RFC3339),
		"workout_id":  fmt.Sprintf("%d", w.ID), "user_id": fmt.Sprintf("%d", w.UserID), "title": w.Title,
		"completed_at": completed.Format(time.RFC3339),
		"total_volume": w.TotalVolume, "total_sets": totalSets, "total_exercises": len(w.Exercises),
		"exercises": exs,
	}
}

func (s *Storage) PendingOutbox(ctx context.Context, limit int) ([]models.OutboxEvent, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,event_id,event_type,payload,created_at FROM outbox_events
		WHERE published_at IS NULL ORDER BY created_at LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.OutboxEvent
	for rows.Next() {
		var e models.OutboxEvent
		if err := rows.Scan(&e.ID, &e.EventID, &e.EventType, &e.Payload, &e.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, nil
}

func (s *Storage) MarkPublished(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE outbox_events SET published_at=NOW(), publish_attempts=publish_attempts+1 WHERE id=$1`, id)
	return err
}
