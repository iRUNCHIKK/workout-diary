package storage

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

func newStatsMock(t *testing.T) (*Storage, pgxmock.PgxPoolIface) {
	t.Helper()
	m, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	return &Storage{pool: m}, m
}

func checkStatsMock(t *testing.T, m pgxmock.PgxPoolIface) {
	t.Helper()
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestIsProcessed(t *testing.T) {
	for _, tc := range []struct {
		name    string
		err     error
		want    bool
		wantErr bool
	}{
		{"processed", nil, true, false}, {"not processed", pgx.ErrNoRows, false, false}, {"database error", errors.New("db"), false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, m := newStatsMock(t)
			row := m.NewRows([]string{"n"})
			if tc.err == nil {
				row.AddRow(1)
				m.ExpectQuery("SELECT 1 FROM processed_events").WithArgs("evt").WillReturnRows(row)
			} else {
				m.ExpectQuery("SELECT 1 FROM processed_events").WithArgs("evt").WillReturnError(tc.err)
			}
			got, err := s.IsProcessed(context.Background(), "evt")
			if got != tc.want || (err != nil) != tc.wantErr {
				t.Fatalf("got=%v err=%v", got, err)
			}
			checkStatsMock(t, m)
		})
	}
}

func TestMarkProcessedAndSaveMethods(t *testing.T) {
	s, m := newStatsMock(t)
	m.ExpectExec("INSERT INTO processed_events").WithArgs("e1", "workout.completed").WillReturnResult(pgxmock.NewResult("INSERT", 1))
	if err := s.MarkProcessed(context.Background(), "e1", "workout.completed"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	m.ExpectExec("INSERT INTO workout_summaries").WithArgs("w1", "u1", "Legs", now, 100.0, 4, 2).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	if err := s.SaveSummary(context.Background(), "w1", "u1", "Legs", now, 100, 4, 2); err != nil {
		t.Fatal(err)
	}
	m.ExpectExec("INSERT INTO exercise_progress").WithArgs("u1", "ex1", "Squat", "w1", now, 80.0, 400.0, 5, 1).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	if err := s.SaveProgress(context.Background(), "u1", "ex1", "Squat", "w1", now, 80, 400, 5, 1); err != nil {
		t.Fatal(err)
	}
	checkStatsMock(t, m)
}

func TestUpsertRecordInsertUpdateAndNoop(t *testing.T) {
	now := time.Now()
	t.Run("insert", func(t *testing.T) {
		s, m := newStatsMock(t)
		m.ExpectQuery("SELECT value FROM personal_records").WithArgs("u", "e", "weight").WillReturnError(pgx.ErrNoRows)
		m.ExpectExec("INSERT INTO personal_records").WithArgs("u", "e", "Squat", "weight", 90.0, "w", now).WillReturnResult(pgxmock.NewResult("INSERT", 1))
		if err := s.UpsertRecord(context.Background(), "u", "e", "Squat", "weight", 90, "w", now); err != nil {
			t.Fatal(err)
		}
		checkStatsMock(t, m)
	})
	t.Run("update", func(t *testing.T) {
		s, m := newStatsMock(t)
		m.ExpectQuery("SELECT value FROM personal_records").WithArgs("u", "e", "weight").WillReturnRows(m.NewRows([]string{"value"}).AddRow(80.0))
		m.ExpectExec("UPDATE personal_records SET value").WithArgs("u", "e", "weight", 90.0, "w", now, "Squat").WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		if err := s.UpsertRecord(context.Background(), "u", "e", "Squat", "weight", 90, "w", now); err != nil {
			t.Fatal(err)
		}
		checkStatsMock(t, m)
	})
	t.Run("no update for lower value", func(t *testing.T) {
		s, m := newStatsMock(t)
		m.ExpectQuery("SELECT value FROM personal_records").WithArgs("u", "e", "weight").WillReturnRows(m.NewRows([]string{"value"}).AddRow(100.0))
		if err := s.UpsertRecord(context.Background(), "u", "e", "Squat", "weight", 90, "w", now); err != nil {
			t.Fatal(err)
		}
		checkStatsMock(t, m)
	})
	t.Run("select error", func(t *testing.T) {
		s, m := newStatsMock(t)
		m.ExpectQuery("SELECT value FROM personal_records").WithArgs("u", "e", "weight").WillReturnError(errors.New("db"))
		if err := s.UpsertRecord(context.Background(), "u", "e", "Squat", "weight", 90, "w", now); err == nil {
			t.Fatal("expected error")
		}
		checkStatsMock(t, m)
	})
}

func TestGetOverview(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		s, m := newStatsMock(t)
		now := time.Now()
		m.ExpectQuery("SELECT COUNT\\(\\*\\)::int").WithArgs("u").WillReturnRows(m.NewRows([]string{"workouts", "sets", "volume", "last"}).AddRow(3, 8, 900.5, pgtype.Timestamptz{Time: now, Valid: true}))
		m.ExpectQuery("SELECT COUNT\\(\\*\\)::int FROM personal_records").WithArgs("u").WillReturnRows(m.NewRows([]string{"count"}).AddRow(2))
		got, err := s.GetOverview(context.Background(), "u")
		if err != nil || got.TotalWorkouts != 3 || got.TotalSets != 8 || got.TotalVolume != 900.5 || got.PersonalRecordsCount != 2 || got.LastWorkoutAt == nil {
			t.Fatalf("got=%+v err=%v", got, err)
		}
		checkStatsMock(t, m)
	})
	t.Run("summary query error", func(t *testing.T) {
		s, m := newStatsMock(t)
		m.ExpectQuery("SELECT COUNT\\(\\*\\)::int").WithArgs("u").WillReturnError(errors.New("db"))
		if _, err := s.GetOverview(context.Background(), "u"); err == nil {
			t.Fatal("expected error")
		}
		checkStatsMock(t, m)
	})
	t.Run("records count error", func(t *testing.T) {
		s, m := newStatsMock(t)
		m.ExpectQuery("SELECT COUNT\\(\\*\\)::int").WithArgs("u").WillReturnRows(m.NewRows([]string{"w", "s", "v", "t"}).AddRow(1, 2, 3.0, nil))
		m.ExpectQuery("SELECT COUNT\\(\\*\\)::int FROM personal_records").WithArgs("u").WillReturnError(errors.New("db"))
		if _, err := s.GetOverview(context.Background(), "u"); err == nil {
			t.Fatal("expected error")
		}
		checkStatsMock(t, m)
	})
}

func TestGetRecords(t *testing.T) {
	t.Run("rows", func(t *testing.T) {
		s, m := newStatsMock(t)
		now := time.Now()
		m.ExpectQuery("SELECT exercise_id,exercise_name,record_type").WithArgs("u").WillReturnRows(m.NewRows([]string{"id", "name", "type", "value", "workout", "at"}).AddRow("e", "Squat", "weight", 100.0, "w", now))
		got, err := s.GetRecords(context.Background(), "u")
		if err != nil || len(got) != 1 || got[0].ExerciseName != "Squat" {
			t.Fatalf("got=%v err=%v", got, err)
		}
		checkStatsMock(t, m)
	})
	t.Run("query error", func(t *testing.T) {
		s, m := newStatsMock(t)
		m.ExpectQuery("SELECT exercise_id,exercise_name").WithArgs("u").WillReturnError(errors.New("db"))
		if _, err := s.GetRecords(context.Background(), "u"); err == nil {
			t.Fatal("expected error")
		}
		checkStatsMock(t, m)
	})
	t.Run("scan error", func(t *testing.T) {
		s, m := newStatsMock(t)
		m.ExpectQuery("SELECT exercise_id,exercise_name").WithArgs("u").WillReturnRows(m.NewRows([]string{"id", "name", "type", "value", "workout", "at"}).AddRow("e", "Squat", "weight", "bad", "w", time.Now()))
		if _, err := s.GetRecords(context.Background(), "u"); err == nil {
			t.Fatal("expected scan error")
		}
		checkStatsMock(t, m)
	})
}

func TestGetHistory(t *testing.T) {
	t.Run("rows", func(t *testing.T) {
		s, m := newStatsMock(t)
		now := time.Now()
		m.ExpectQuery("SELECT workout_id,user_id,title").WithArgs("u").WillReturnRows(m.NewRows([]string{"wid", "uid", "title", "at", "volume", "sets", "exercises"}).AddRow("w", "u", "Legs", now, 500.0, 8, 3))
		got, err := s.GetHistory(context.Background(), "u")
		if err != nil || len(got) != 1 || got[0].Title != "Legs" {
			t.Fatalf("got=%v err=%v", got, err)
		}
		checkStatsMock(t, m)
	})
	t.Run("query error", func(t *testing.T) {
		s, m := newStatsMock(t)
		m.ExpectQuery("SELECT workout_id,user_id,title").WithArgs("u").WillReturnError(errors.New("db"))
		if _, err := s.GetHistory(context.Background(), "u"); err == nil {
			t.Fatal("expected error")
		}
		checkStatsMock(t, m)
	})
}

func TestGetProgress(t *testing.T) {
	t.Run("rows", func(t *testing.T) {
		s, m := newStatsMock(t)
		now := time.Now()
		m.ExpectQuery("SELECT workout_id,completed_at,max_weight_kg").WithArgs("u", "e").WillReturnRows(m.NewRows([]string{"wid", "at", "max", "volume", "reps", "sets", "name"}).AddRow("w", now, 90.0, 450.0, 5, 1, "Squat"))
		got, name, err := s.GetProgress(context.Background(), "u", "e")
		if err != nil || len(got) != 1 || name != "Squat" || got[0].MaxWeightKg != 90 {
			t.Fatalf("got=%v name=%q err=%v", got, name, err)
		}
		checkStatsMock(t, m)
	})
	t.Run("query error", func(t *testing.T) {
		s, m := newStatsMock(t)
		m.ExpectQuery("SELECT workout_id,completed_at,max_weight_kg").WithArgs("u", "e").WillReturnError(errors.New("db"))
		if _, _, err := s.GetProgress(context.Background(), "u", "e"); err == nil {
			t.Fatal("expected error")
		}
		checkStatsMock(t, m)
	})
	t.Run("scan error", func(t *testing.T) {
		s, m := newStatsMock(t)
		m.ExpectQuery("SELECT workout_id,completed_at,max_weight_kg").WithArgs("u", "e").WillReturnRows(m.NewRows([]string{"wid", "at", "max", "volume", "reps", "sets", "name"}).AddRow("w", time.Now(), "bad", 1.0, 2, 1, "Squat"))
		if _, _, err := s.GetProgress(context.Background(), "u", "e"); err == nil {
			t.Fatal("expected scan error")
		}
		checkStatsMock(t, m)
	})
}

func TestStorageMethodsPropagateExecErrors(t *testing.T) {
	s, m := newStatsMock(t)
	m.ExpectExec(regexp.QuoteMeta("INSERT INTO processed_events")).WithArgs("e", "type").WillReturnError(errors.New("insert"))
	if err := s.MarkProcessed(context.Background(), "e", "type"); err == nil {
		t.Fatal("expected MarkProcessed error")
	}
	now := time.Now()
	m.ExpectExec("INSERT INTO workout_summaries").WithArgs("w", "u", "t", now, 1.0, 1, 1).WillReturnError(errors.New("summary"))
	if err := s.SaveSummary(context.Background(), "w", "u", "t", now, 1, 1, 1); err == nil {
		t.Fatal("expected SaveSummary error")
	}
	m.ExpectExec("INSERT INTO exercise_progress").WithArgs("u", "e", "n", "w", now, 1.0, 1.0, 1, 1).WillReturnError(errors.New("progress"))
	if err := s.SaveProgress(context.Background(), "u", "e", "n", "w", now, 1, 1, 1, 1); err == nil {
		t.Fatal("expected SaveProgress error")
	}
	checkStatsMock(t, m)
}

func TestGetOverviewWithoutCompletedWorkouts(t *testing.T) {
	s, m := newStatsMock(t)
	m.ExpectQuery("SELECT COUNT\\(\\*\\)::int").WithArgs("u").WillReturnRows(
		m.NewRows([]string{"workouts", "sets", "volume", "last"}).AddRow(0, 0, 0.0, nil),
	)
	m.ExpectQuery("SELECT COUNT\\(\\*\\)::int FROM personal_records").WithArgs("u").WillReturnRows(
		m.NewRows([]string{"count"}).AddRow(0),
	)
	got, err := s.GetOverview(context.Background(), "u")
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalWorkouts != 0 || got.LastWorkoutAt != nil || got.PersonalRecordsCount != 0 {
		t.Fatalf("unexpected empty overview: %+v", got)
	}
	checkStatsMock(t, m)
}

func TestUpsertRecordWriteErrors(t *testing.T) {
	now := time.Now()
	t.Run("insert error", func(t *testing.T) {
		s, m := newStatsMock(t)
		m.ExpectQuery("SELECT value FROM personal_records").WithArgs("u", "e", "weight").WillReturnError(pgx.ErrNoRows)
		m.ExpectExec("INSERT INTO personal_records").WithArgs("u", "e", "Squat", "weight", 90.0, "w", now).WillReturnError(errors.New("insert failed"))
		if err := s.UpsertRecord(context.Background(), "u", "e", "Squat", "weight", 90, "w", now); err == nil {
			t.Fatal("expected insert error")
		}
		checkStatsMock(t, m)
	})
	t.Run("update error", func(t *testing.T) {
		s, m := newStatsMock(t)
		m.ExpectQuery("SELECT value FROM personal_records").WithArgs("u", "e", "weight").WillReturnRows(m.NewRows([]string{"value"}).AddRow(80.0))
		m.ExpectExec("UPDATE personal_records SET value").WithArgs("u", "e", "weight", 90.0, "w", now, "Squat").WillReturnError(errors.New("update failed"))
		if err := s.UpsertRecord(context.Background(), "u", "e", "Squat", "weight", 90, "w", now); err == nil {
			t.Fatal("expected update error")
		}
		checkStatsMock(t, m)
	})
}

func TestGetRecordsReturnsRowsIterationError(t *testing.T) {
	s, m := newStatsMock(t)
	rows := m.NewRows([]string{"id", "name", "type", "value", "workout", "at"}).AddRow("e1", "Squat", "weight", 80.0, "w1", time.Now())
	rows.RowError(0, errors.New("row stream failed"))
	m.ExpectQuery("SELECT exercise_id,exercise_name,record_type").WithArgs("u").WillReturnRows(rows)
	if _, err := s.GetRecords(context.Background(), "u"); err == nil {
		t.Fatal("expected rows iteration error")
	}
	checkStatsMock(t, m)
}

func TestGetHistoryScanAndIterationErrors(t *testing.T) {
	t.Run("scan error", func(t *testing.T) {
		s, m := newStatsMock(t)
		m.ExpectQuery("SELECT workout_id,user_id,title").WithArgs("u").WillReturnRows(
			m.NewRows([]string{"wid", "uid", "title", "at", "volume", "sets", "exercises"}).AddRow("w", "u", "Legs", "bad-time", 10.0, 1, 1),
		)
		if _, err := s.GetHistory(context.Background(), "u"); err == nil {
			t.Fatal("expected scan error")
		}
		checkStatsMock(t, m)
	})
	t.Run("iteration error", func(t *testing.T) {
		s, m := newStatsMock(t)
		rows := m.NewRows([]string{"wid", "uid", "title", "at", "volume", "sets", "exercises"}).AddRow("w", "u", "Legs", time.Now(), 10.0, 1, 1)
		rows.RowError(0, errors.New("row stream failed"))
		m.ExpectQuery("SELECT workout_id,user_id,title").WithArgs("u").WillReturnRows(rows)
		if _, err := s.GetHistory(context.Background(), "u"); err == nil {
			t.Fatal("expected iteration error")
		}
		checkStatsMock(t, m)
	})
}

func TestGetProgressReturnsRowsIterationError(t *testing.T) {
	s, m := newStatsMock(t)
	rows := m.NewRows([]string{"wid", "at", "max", "volume", "reps", "sets", "name"}).AddRow("w", time.Now(), 80.0, 400.0, 5, 1, "Squat")
	rows.RowError(0, errors.New("row stream failed"))
	m.ExpectQuery("SELECT workout_id,completed_at,max_weight_kg").WithArgs("u", "e").WillReturnRows(rows)
	if _, _, err := s.GetProgress(context.Background(), "u", "e"); err == nil {
		t.Fatal("expected iteration error")
	}
	checkStatsMock(t, m)
}

func TestGetHistoryReturnsRowsIterationError(t *testing.T) {
	s, m := newStatsMock(t)
	rows := m.NewRows([]string{"wid", "uid", "title", "at", "volume", "sets", "exercises"}).
		AddRow("w", "u", "Legs", time.Now(), 500.0, 8, 3).
		RowError(0, errors.New("row stream failed"))
	m.ExpectQuery("SELECT workout_id,user_id,title").WithArgs("u").WillReturnRows(rows)
	if _, err := s.GetHistory(context.Background(), "u"); err == nil {
		t.Fatal("expected rows iteration error")
	}
	checkStatsMock(t, m)
}
