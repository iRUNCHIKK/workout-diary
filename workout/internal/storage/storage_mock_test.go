package storage

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

func newMockStorage(t *testing.T) (*Storage, pgxmock.PgxPoolIface) {
	t.Helper()
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mock.Close)
	return &Storage{pool: mock}, mock
}

func assertMock(t *testing.T, mock pgxmock.PgxPoolIface) {
	t.Helper()
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet DB expectations: %v", err)
	}
}

func TestListExercises(t *testing.T) {
	s, m := newMockStorage(t)
	now := time.Now()
	m.ExpectQuery(regexp.QuoteMeta("SELECT id,name,muscle_group,description,created_at FROM exercises ORDER BY id")).
		WillReturnRows(m.NewRows([]string{"id", "name", "muscle_group", "description", "created_at"}).AddRow(int64(1), "Squat", "legs", "", now))
	got, err := s.ListExercises(context.Background())
	if err != nil || len(got) != 1 || got[0].Name != "Squat" {
		t.Fatalf("got=%v err=%v", got, err)
	}
	assertMock(t, m)
}

func TestListExercisesQueryError(t *testing.T) {
	s, m := newMockStorage(t)
	m.ExpectQuery("SELECT id,name,muscle_group").WillReturnError(errors.New("db unavailable"))
	if _, err := s.ListExercises(context.Background()); err == nil {
		t.Fatal("expected query error")
	}
	assertMock(t, m)
}

func TestCreateExercise(t *testing.T) {
	s, m := newMockStorage(t)
	m.ExpectQuery("INSERT INTO exercises").WithArgs("Bench", "chest", "press", pgxmock.AnyArg()).WillReturnRows(m.NewRows([]string{"id"}).AddRow(int64(7)))
	got, err := s.CreateExercise(context.Background(), "Bench", "chest", "press")
	if err != nil || got.ID != 7 || got.Name != "Bench" || got.CreatedAt.IsZero() {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	assertMock(t, m)
}

func TestCreateWorkout(t *testing.T) {
	s, m := newMockStorage(t)
	date := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	m.ExpectQuery("INSERT INTO workouts").WithArgs(int64(3), "Leg day", "", "draft", date, pgxmock.AnyArg(), pgxmock.AnyArg()).WillReturnRows(m.NewRows([]string{"id"}).AddRow(int64(12)))
	got, err := s.CreateWorkout(context.Background(), 3, "Leg day", "", date)
	if err != nil || got.ID != 12 || got.Status != "draft" || got.UserID != 3 {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	assertMock(t, m)
}

func TestGetWorkoutNotFound(t *testing.T) {
	s, m := newMockStorage(t)
	m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(99)).
		WillReturnError(pgx.ErrNoRows)
	got, err := s.GetWorkout(context.Background(), 99)
	if got != nil || !errors.Is(err, ErrNotFound) {
		t.Fatalf("got=%v err=%v", got, err)
	}
	assertMock(t, m)
}

func TestGetWorkoutWithExerciseAndSets(t *testing.T) {
	s, m := newMockStorage(t)
	now := time.Now()
	m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(5)).
		WillReturnRows(m.NewRows([]string{"id", "user_id", "title", "description", "status", "date", "created_at", "updated_at", "completed_at"}).
			AddRow(int64(5), int64(2), "Workout", "", "draft", now, now, now, nil))
	m.ExpectQuery("SELECT we.id, we.workout_id, we.exercise_id").WithArgs(int64(5)).
		WillReturnRows(m.NewRows([]string{"id", "workout_id", "exercise_id", "name", "muscle_group", "position"}).AddRow(int64(8), int64(5), int64(4), "Squat", "legs", 1))
	m.ExpectQuery("SELECT id,workout_exercise_id,set_number").WithArgs(int64(8)).
		WillReturnRows(m.NewRows([]string{"id", "workout_exercise_id", "set_number", "weight_kg", "reps", "comment", "created_at"}).AddRow(int64(10), int64(8), 1, 80.0, 5, "", now))
	got, err := s.GetWorkout(context.Background(), 5)
	if err != nil || len(got.Exercises) != 1 || len(got.Exercises[0].Sets) != 1 || got.TotalVolume != 400 {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	assertMock(t, m)
}

func TestListWorkoutsEmptyReturnsNonNilSlice(t *testing.T) {
	s, m := newMockStorage(t)
	m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(3)).
		WillReturnRows(m.NewRows([]string{"id", "user_id", "title", "description", "status", "date", "created_at", "updated_at", "completed_at"}))
	got, err := s.ListWorkouts(context.Background(), 3)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("got=%v err=%v", got, err)
	}
	assertMock(t, m)
}

func TestDeleteWorkout(t *testing.T) {
	s, m := newMockStorage(t)
	m.ExpectExec("DELETE FROM workouts").WithArgs(int64(4)).WillReturnResult(pgxmock.NewResult("DELETE", 1))
	if err := s.DeleteWorkout(context.Background(), 4); err != nil {
		t.Fatal(err)
	}
	assertMock(t, m)
}

func TestAddExercise(t *testing.T) {
	s, m := newMockStorage(t)
	m.ExpectQuery("INSERT INTO workout_exercises").WithArgs(int64(2), int64(6), 1).WillReturnRows(m.NewRows([]string{"id"}).AddRow(int64(9)))
	m.ExpectQuery("SELECT name,muscle_group FROM exercises").WithArgs(int64(6)).
		WillReturnRows(m.NewRows([]string{"name", "muscle_group"}).AddRow("Deadlift", "back"))
	got, err := s.AddExercise(context.Background(), 2, 6, 1)
	if err != nil || got.ID != 9 || got.ExerciseName != "Deadlift" || got.MuscleGroup != "back" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	assertMock(t, m)
}

func TestAddExerciseInsertError(t *testing.T) {
	s, m := newMockStorage(t)
	m.ExpectQuery("INSERT INTO workout_exercises").WithArgs(int64(2), int64(6), 1).WillReturnError(errors.New("constraint"))
	if _, err := s.AddExercise(context.Background(), 2, 6, 1); err == nil {
		t.Fatal("expected insert error")
	}
	assertMock(t, m)
}

func TestAddSet(t *testing.T) {
	s, m := newMockStorage(t)
	m.ExpectQuery("INSERT INTO sets").WithArgs(int64(9), 1, float64(75), 8, "good", pgxmock.AnyArg()).WillReturnRows(m.NewRows([]string{"id"}).AddRow(int64(11)))
	got, err := s.AddSet(context.Background(), 9, 1, 75, 8, "good")
	if err != nil || got.ID != 11 || got.WeightKg != 75 || got.Reps != 8 {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	assertMock(t, m)
}

func TestPendingOutboxAndMarkPublished(t *testing.T) {
	s, m := newMockStorage(t)
	now := time.Now()
	m.ExpectQuery("SELECT id,event_id,event_type,payload,created_at FROM outbox_events").WithArgs(20).
		WillReturnRows(m.NewRows([]string{"id", "event_id", "event_type", "payload", "created_at"}).AddRow(int64(1), "evt-1", "workout.completed", []byte(`{}`), now))
	got, err := s.PendingOutbox(context.Background(), 20)
	if err != nil || len(got) != 1 || got[0].EventID != "evt-1" {
		t.Fatalf("got=%v err=%v", got, err)
	}
	m.ExpectExec("UPDATE outbox_events SET published_at").WithArgs(int64(1)).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	if err := s.MarkPublished(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	assertMock(t, m)
}

func TestMarkPublishedReturnsDatabaseError(t *testing.T) {
	s, m := newMockStorage(t)
	m.ExpectExec("UPDATE outbox_events SET published_at").WithArgs(int64(1)).WillReturnError(errors.New("write failed"))
	if err := s.MarkPublished(context.Background(), 1); err == nil {
		t.Fatal("expected update error")
	}
	assertMock(t, m)
}

func TestCompleteWorkoutRejectsAnotherUsersWorkout(t *testing.T) {
	s, m := newMockStorage(t)
	now := time.Now()
	m.ExpectBegin()
	m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(5)).
		WillReturnRows(m.NewRows([]string{"id", "user_id", "title", "description", "status", "date", "created_at", "updated_at", "completed_at"}).
			AddRow(int64(5), int64(99), "Workout", "", "draft", now, now, now, nil))
	m.ExpectQuery("SELECT we.id, we.workout_id, we.exercise_id").WithArgs(int64(5)).
		WillReturnRows(m.NewRows([]string{"id", "workout_id", "exercise_id", "name", "muscle_group", "position"}))
	m.ExpectRollback()
	if _, err := s.CompleteWorkoutWithOutbox(context.Background(), 5, 2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err=%v, want ErrNotFound", err)
	}
	assertMock(t, m)
}

func TestCompleteWorkoutRejectsEmptyWorkout(t *testing.T) {
	s, m := newMockStorage(t)
	now := time.Now()
	m.ExpectBegin()
	m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(5)).
		WillReturnRows(m.NewRows([]string{"id", "user_id", "title", "description", "status", "date", "created_at", "updated_at", "completed_at"}).
			AddRow(int64(5), int64(2), "Workout", "", "draft", now, now, now, nil))
	m.ExpectQuery("SELECT we.id, we.workout_id, we.exercise_id").WithArgs(int64(5)).
		WillReturnRows(m.NewRows([]string{"id", "workout_id", "exercise_id", "name", "muscle_group", "position"}))
	m.ExpectRollback()
	if _, err := s.CompleteWorkoutWithOutbox(context.Background(), 5, 2); err == nil || err.Error() != "no exercises" {
		t.Fatalf("err=%v, want no exercises", err)
	}
	assertMock(t, m)
}

func TestCompleteWorkoutAlreadyCompleted(t *testing.T) {
	s, m := newMockStorage(t)
	now := time.Now()
	m.ExpectBegin()
	m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(5)).
		WillReturnRows(m.NewRows([]string{"id", "user_id", "title", "description", "status", "date", "created_at", "updated_at", "completed_at"}).
			AddRow(int64(5), int64(2), "Workout", "", "completed", now, now, now, nil))
	m.ExpectQuery("SELECT we.id, we.workout_id, we.exercise_id").WithArgs(int64(5)).
		WillReturnRows(m.NewRows([]string{"id", "workout_id", "exercise_id", "name", "muscle_group", "position"}).AddRow(int64(8), int64(5), int64(4), "Squat", "legs", 1))
	m.ExpectQuery("SELECT id,workout_exercise_id,set_number").WithArgs(int64(8)).
		WillReturnRows(m.NewRows([]string{"id", "workout_exercise_id", "set_number", "weight_kg", "reps", "comment", "created_at"}).AddRow(int64(10), int64(8), 1, 80.0, 5, "", now))
	m.ExpectRollback()
	if _, err := s.CompleteWorkoutWithOutbox(context.Background(), 5, 2); err == nil || err.Error() != "already completed" {
		t.Fatalf("err=%v, want already completed", err)
	}
	assertMock(t, m)
}

func TestCompleteWorkoutWritesOutboxAndCommits(t *testing.T) {
	s, m := newMockStorage(t)
	now := time.Now()
	m.ExpectBegin()
	m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(5)).
		WillReturnRows(m.NewRows([]string{"id", "user_id", "title", "description", "status", "date", "created_at", "updated_at", "completed_at"}).
			AddRow(int64(5), int64(2), "Workout", "", "draft", now, now, now, nil))
	m.ExpectQuery("SELECT we.id, we.workout_id, we.exercise_id").WithArgs(int64(5)).
		WillReturnRows(m.NewRows([]string{"id", "workout_id", "exercise_id", "name", "muscle_group", "position"}).AddRow(int64(8), int64(5), int64(4), "Squat", "legs", 1))
	m.ExpectQuery("SELECT id,workout_exercise_id,set_number").WithArgs(int64(8)).
		WillReturnRows(m.NewRows([]string{"id", "workout_exercise_id", "set_number", "weight_kg", "reps", "comment", "created_at"}).AddRow(int64(10), int64(8), 1, 80.0, 5, "", now))
	m.ExpectExec("UPDATE workouts SET status='completed'").WithArgs(int64(5), pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	m.ExpectExec("INSERT INTO outbox_events").WithArgs(pgxmock.AnyArg(), "workout.completed", pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	m.ExpectCommit()
	got, err := s.CompleteWorkoutWithOutbox(context.Background(), 5, 2)
	if err != nil || got.Status != "completed" || got.CompletedAt == nil || got.TotalVolume != 400 {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	assertMock(t, m)
}

func TestCompleteWorkoutBeginFailure(t *testing.T) {
	s, m := newMockStorage(t)
	m.ExpectBegin().WillReturnError(errors.New("transaction unavailable"))
	if _, err := s.CompleteWorkoutWithOutbox(context.Background(), 1, 1); err == nil {
		t.Fatal("expected transaction begin error")
	}
	assertMock(t, m)
}

func TestListExercisesScanError(t *testing.T) {
	s, m := newMockStorage(t)
	m.ExpectQuery("SELECT id,name,muscle_group,description,created_at FROM exercises").
		WillReturnRows(m.NewRows([]string{"id", "name", "muscle_group", "description", "created_at"}).AddRow("bad-id", "Squat", "legs", "", time.Now()))
	if _, err := s.ListExercises(context.Background()); err == nil {
		t.Fatal("expected scan error")
	}
	assertMock(t, m)
}

func TestListWorkoutsRowsAndErrors(t *testing.T) {
	t.Run("non-empty", func(t *testing.T) {
		s, m := newMockStorage(t)
		now := time.Now()
		m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(3)).
			WillReturnRows(m.NewRows([]string{"id", "user_id", "title", "description", "status", "date", "created_at", "updated_at", "completed_at"}).AddRow(int64(2), int64(3), "Push", "", "draft", now, now, now, nil))
		got, err := s.ListWorkouts(context.Background(), 3)
		if err != nil || len(got) != 1 || got[0].Title != "Push" {
			t.Fatalf("got=%v err=%v", got, err)
		}
		assertMock(t, m)
	})
	t.Run("query error", func(t *testing.T) {
		s, m := newMockStorage(t)
		m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(3)).WillReturnError(errors.New("db"))
		if _, err := s.ListWorkouts(context.Background(), 3); err == nil {
			t.Fatal("expected error")
		}
		assertMock(t, m)
	})
	t.Run("scan error", func(t *testing.T) {
		s, m := newMockStorage(t)
		now := time.Now()
		m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(3)).WillReturnRows(m.NewRows([]string{"id", "user_id", "title", "description", "status", "date", "created_at", "updated_at", "completed_at"}).AddRow("bad", int64(3), "Push", "", "draft", now, now, now, nil))
		if _, err := s.ListWorkouts(context.Background(), 3); err == nil {
			t.Fatal("expected scan error")
		}
		assertMock(t, m)
	})
}

func TestGetWorkoutDatabaseErrors(t *testing.T) {
	t.Run("main query", func(t *testing.T) {
		s, m := newMockStorage(t)
		m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(5)).WillReturnError(errors.New("db"))
		if _, err := s.GetWorkout(context.Background(), 5); err == nil {
			t.Fatal("expected error")
		}
		assertMock(t, m)
	})
	t.Run("exercise query", func(t *testing.T) {
		s, m := newMockStorage(t)
		now := time.Now()
		m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(5)).WillReturnRows(m.NewRows([]string{"id", "user_id", "title", "description", "status", "date", "created_at", "updated_at", "completed_at"}).AddRow(int64(5), int64(2), "Workout", "", "draft", now, now, now, nil))
		m.ExpectQuery("SELECT we.id, we.workout_id, we.exercise_id").WithArgs(int64(5)).WillReturnError(errors.New("db"))
		if _, err := s.GetWorkout(context.Background(), 5); err == nil {
			t.Fatal("expected error")
		}
		assertMock(t, m)
	})
	t.Run("exercise scan", func(t *testing.T) {
		s, m := newMockStorage(t)
		now := time.Now()
		m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(5)).WillReturnRows(m.NewRows([]string{"id", "user_id", "title", "description", "status", "date", "created_at", "updated_at", "completed_at"}).AddRow(int64(5), int64(2), "Workout", "", "draft", now, now, now, nil))
		m.ExpectQuery("SELECT we.id, we.workout_id, we.exercise_id").WithArgs(int64(5)).WillReturnRows(m.NewRows([]string{"id", "workout_id", "exercise_id", "name", "muscle_group", "position"}).AddRow("bad", int64(5), int64(4), "Squat", "legs", 1))
		if _, err := s.GetWorkout(context.Background(), 5); err == nil {
			t.Fatal("expected scan error")
		}
		assertMock(t, m)
	})
	t.Run("set query", func(t *testing.T) {
		s, m := newMockStorage(t)
		now := time.Now()
		m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(5)).WillReturnRows(m.NewRows([]string{"id", "user_id", "title", "description", "status", "date", "created_at", "updated_at", "completed_at"}).AddRow(int64(5), int64(2), "Workout", "", "draft", now, now, now, nil))
		m.ExpectQuery("SELECT we.id, we.workout_id, we.exercise_id").WithArgs(int64(5)).WillReturnRows(m.NewRows([]string{"id", "workout_id", "exercise_id", "name", "muscle_group", "position"}).AddRow(int64(8), int64(5), int64(4), "Squat", "legs", 1))
		m.ExpectQuery("SELECT id,workout_exercise_id,set_number").WithArgs(int64(8)).WillReturnError(errors.New("db"))
		if _, err := s.GetWorkout(context.Background(), 5); err == nil {
			t.Fatal("expected error")
		}
		assertMock(t, m)
	})
}

func TestAddExerciseIgnoresExerciseDetailsLookupFailure(t *testing.T) {
	s, m := newMockStorage(t)
	m.ExpectQuery("INSERT INTO workout_exercises").WithArgs(int64(2), int64(6), 1).WillReturnRows(m.NewRows([]string{"id"}).AddRow(int64(9)))
	m.ExpectQuery("SELECT name,muscle_group FROM exercises").WithArgs(int64(6)).WillReturnError(errors.New("lookup failed"))
	got, err := s.AddExercise(context.Background(), 2, 6, 1)
	if err != nil || got.ID != 9 {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	assertMock(t, m)
}

func TestPendingOutboxErrors(t *testing.T) {
	t.Run("query error", func(t *testing.T) {
		s, m := newMockStorage(t)
		m.ExpectQuery("SELECT id,event_id,event_type,payload,created_at FROM outbox_events").WithArgs(10).WillReturnError(errors.New("db"))
		if _, err := s.PendingOutbox(context.Background(), 10); err == nil {
			t.Fatal("expected error")
		}
		assertMock(t, m)
	})
	t.Run("scan error", func(t *testing.T) {
		s, m := newMockStorage(t)
		m.ExpectQuery("SELECT id,event_id,event_type,payload,created_at FROM outbox_events").WithArgs(10).WillReturnRows(m.NewRows([]string{"id", "event_id", "event_type", "payload", "created_at"}).AddRow("bad", "e", "type", []byte("{}"), time.Now()))
		if _, err := s.PendingOutbox(context.Background(), 10); err == nil {
			t.Fatal("expected scan error")
		}
		assertMock(t, m)
	})
}

func TestCompleteWorkoutTransactionFailures(t *testing.T) {
	setupWorkout := func(t *testing.T, s *Storage, m pgxmock.PgxPoolIface) {
		t.Helper()
		now := time.Now()
		m.ExpectQuery("SELECT id,user_id,title,description,status,date").WithArgs(int64(5)).WillReturnRows(m.NewRows([]string{"id", "user_id", "title", "description", "status", "date", "created_at", "updated_at", "completed_at"}).AddRow(int64(5), int64(2), "Workout", "", "draft", now, now, now, nil))
		m.ExpectQuery("SELECT we.id, we.workout_id, we.exercise_id").WithArgs(int64(5)).WillReturnRows(m.NewRows([]string{"id", "workout_id", "exercise_id", "name", "muscle_group", "position"}).AddRow(int64(8), int64(5), int64(4), "Squat", "legs", 1))
		m.ExpectQuery("SELECT id,workout_exercise_id,set_number").WithArgs(int64(8)).WillReturnRows(m.NewRows([]string{"id", "workout_exercise_id", "set_number", "weight_kg", "reps", "comment", "created_at"}).AddRow(int64(10), int64(8), 1, 80.0, 5, "", now))
	}
	t.Run("update failure", func(t *testing.T) {
		s, m := newMockStorage(t)
		m.ExpectBegin()
		setupWorkout(t, s, m)
		m.ExpectExec("UPDATE workouts SET status='completed'").WithArgs(int64(5), pgxmock.AnyArg()).WillReturnError(errors.New("update"))
		m.ExpectRollback()
		if _, err := s.CompleteWorkoutWithOutbox(context.Background(), 5, 2); err == nil {
			t.Fatal("expected error")
		}
		assertMock(t, m)
	})
	t.Run("outbox failure", func(t *testing.T) {
		s, m := newMockStorage(t)
		m.ExpectBegin()
		setupWorkout(t, s, m)
		m.ExpectExec("UPDATE workouts SET status='completed'").WithArgs(int64(5), pgxmock.AnyArg()).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		m.ExpectExec("INSERT INTO outbox_events").WithArgs(pgxmock.AnyArg(), "workout.completed", pgxmock.AnyArg(), pgxmock.AnyArg()).WillReturnError(errors.New("outbox"))
		m.ExpectRollback()
		if _, err := s.CompleteWorkoutWithOutbox(context.Background(), 5, 2); err == nil {
			t.Fatal("expected error")
		}
		assertMock(t, m)
	})
	t.Run("commit failure", func(t *testing.T) {
		s, m := newMockStorage(t)
		m.ExpectBegin()
		setupWorkout(t, s, m)
		m.ExpectExec("UPDATE workouts SET status='completed'").WithArgs(int64(5), pgxmock.AnyArg()).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		m.ExpectExec("INSERT INTO outbox_events").WithArgs(pgxmock.AnyArg(), "workout.completed", pgxmock.AnyArg(), pgxmock.AnyArg()).WillReturnResult(pgxmock.NewResult("INSERT", 1))
		m.ExpectCommit().WillReturnError(errors.New("commit"))
		m.ExpectRollback()
		if _, err := s.CompleteWorkoutWithOutbox(context.Background(), 5, 2); err == nil {
			t.Fatal("expected error")
		}
		assertMock(t, m)
	})
}

func TestCreateMethodsReturnInsertErrors(t *testing.T) {
	t.Run("exercise", func(t *testing.T) {
		s, m := newMockStorage(t)
		m.ExpectQuery("INSERT INTO exercises").WithArgs("Bench", "chest", "", pgxmock.AnyArg()).WillReturnError(errors.New("insert"))
		if _, err := s.CreateExercise(context.Background(), "Bench", "chest", ""); err == nil {
			t.Fatal("expected error")
		}
		assertMock(t, m)
	})
	t.Run("workout", func(t *testing.T) {
		s, m := newMockStorage(t)
		date := time.Now()
		m.ExpectQuery("INSERT INTO workouts").WithArgs(int64(1), "Workout", "", "draft", date, pgxmock.AnyArg(), pgxmock.AnyArg()).WillReturnError(errors.New("insert"))
		if _, err := s.CreateWorkout(context.Background(), 1, "Workout", "", date); err == nil {
			t.Fatal("expected error")
		}
		assertMock(t, m)
	})
	t.Run("set", func(t *testing.T) {
		s, m := newMockStorage(t)
		m.ExpectQuery("INSERT INTO sets").WithArgs(int64(1), 1, float64(50), 5, "", pgxmock.AnyArg()).WillReturnError(errors.New("insert"))
		if _, err := s.AddSet(context.Background(), 1, 1, 50, 5, ""); err == nil {
			t.Fatal("expected error")
		}
		assertMock(t, m)
	})
}

func TestDeleteWorkoutReturnsDatabaseError(t *testing.T) {
	s, m := newMockStorage(t)
	m.ExpectExec("DELETE FROM workouts").WithArgs(int64(4)).WillReturnError(errors.New("delete failed"))
	if err := s.DeleteWorkout(context.Background(), 4); err == nil {
		t.Fatal("expected error")
	}
	assertMock(t, m)
}
