package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/workout-diary/workout/internal/models"
	"github.com/workout-diary/workout/internal/storage"
)

type apiFakeStore struct {
	exercises       []models.Exercise
	workouts        []models.Workout
	workout         *models.Workout
	exercise        *models.Exercise
	workoutExercise *models.WorkoutExercise
	set             *models.Set
	err             error
	getWorkoutErr   error
	deleteErr       error
	calls           int
}

func (f *apiFakeStore) ListExercises(context.Context) ([]models.Exercise, error) {
	f.calls++
	return f.exercises, f.err
}
func (f *apiFakeStore) CreateExercise(_ context.Context, n, g, d string) (*models.Exercise, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	if f.exercise != nil {
		return f.exercise, nil
	}
	return &models.Exercise{Name: n, MuscleGroup: g, Description: d}, nil
}
func (f *apiFakeStore) ListWorkouts(context.Context, int64) ([]models.Workout, error) {
	f.calls++
	return f.workouts, f.err
}
func (f *apiFakeStore) CreateWorkout(_ context.Context, u int64, t, d string, at time.Time) (*models.Workout, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return &models.Workout{UserID: u, Title: t, Description: d, Date: at}, nil
}
func (f *apiFakeStore) GetWorkout(context.Context, int64) (*models.Workout, error) {
	f.calls++
	if f.getWorkoutErr != nil {
		return nil, f.getWorkoutErr
	}
	return f.workout, f.err
}
func (f *apiFakeStore) DeleteWorkout(context.Context, int64) error {
	f.calls++
	if f.deleteErr != nil {
		return f.deleteErr
	}
	return f.err
}
func (f *apiFakeStore) AddExercise(context.Context, int64, int64, int) (*models.WorkoutExercise, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.workoutExercise, nil
}
func (f *apiFakeStore) AddSet(context.Context, int64, int, float64, int, string) (*models.Set, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.set, nil
}
func (f *apiFakeStore) CompleteWorkoutWithOutbox(context.Context, int64, int64) (*models.Workout, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.workout, nil
}

type apiFakePublisher struct{ calls int }

func (p *apiFakePublisher) FlushNow(context.Context) { p.calls++ }

func serveWorkout(s *Server, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}
func TestExerciseHandlers(t *testing.T) {
	t.Run("list success", func(t *testing.T) {
		f := &apiFakeStore{}
		w := serveWorkout(NewServer(f, nil), http.MethodGet, "/api/v1/exercises", "")
		if w.Code != 200 || f.calls != 1 {
			t.Fatalf("status=%d calls=%d", w.Code, f.calls)
		}
	})
	t.Run("create success", func(t *testing.T) {
		f := &apiFakeStore{}
		w := serveWorkout(NewServer(f, nil), http.MethodPost, "/api/v1/exercises", `{"name":"Squat","muscle_group":"legs"}`)
		if w.Code != 201 {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
	})
	t.Run("invalid json", func(t *testing.T) {
		w := serveWorkout(NewServer(&apiFakeStore{}, nil), http.MethodPost, "/api/v1/exercises", "{")
		if w.Code != 400 {
			t.Fatalf("status=%d", w.Code)
		}
	})
	t.Run("required fields", func(t *testing.T) {
		w := serveWorkout(NewServer(&apiFakeStore{}, nil), http.MethodPost, "/api/v1/exercises", `{"name":"Squat"}`)
		if w.Code != 400 {
			t.Fatalf("status=%d", w.Code)
		}
	})
	t.Run("storage error", func(t *testing.T) {
		w := serveWorkout(NewServer(&apiFakeStore{err: errors.New("db")}, nil), http.MethodGet, "/api/v1/exercises", "")
		if w.Code != 500 {
			t.Fatalf("status=%d", w.Code)
		}
	})
}
func TestWorkoutCollectionHandlers(t *testing.T) {
	t.Run("list success", func(t *testing.T) {
		w := serveWorkout(NewServer(&apiFakeStore{}, nil), http.MethodGet, "/api/v1/workouts", "")
		if w.Code != 200 {
			t.Fatalf("status=%d", w.Code)
		}
	})
	t.Run("create success", func(t *testing.T) {
		w := serveWorkout(NewServer(&apiFakeStore{}, nil), http.MethodPost, "/api/v1/workouts", `{"title":"Leg day"}`)
		if w.Code != 201 {
			t.Fatalf("status=%d", w.Code)
		}
	})
	t.Run("empty title", func(t *testing.T) {
		w := serveWorkout(NewServer(&apiFakeStore{}, nil), http.MethodPost, "/api/v1/workouts", `{"title":""}`)
		if w.Code != 400 {
			t.Fatalf("status=%d", w.Code)
		}
	})
	t.Run("bad json", func(t *testing.T) {
		w := serveWorkout(NewServer(&apiFakeStore{}, nil), http.MethodPost, "/api/v1/workouts", "{")
		if w.Code != 400 {
			t.Fatalf("status=%d", w.Code)
		}
	})
}
func TestWorkoutSubroutesValidationAndErrors(t *testing.T) {
	cases := []struct {
		name, method, path, body string
		store                    *apiFakeStore
		want                     int
	}{
		{"bad id", http.MethodDelete, "/api/v1/workouts/no", "", &apiFakeStore{}, 400},
		{"not found delete", http.MethodDelete, "/api/v1/workouts/1", "", &apiFakeStore{err: storage.ErrNotFound}, 404},
		{"completed delete", http.MethodDelete, "/api/v1/workouts/1", "", &apiFakeStore{workout: &models.Workout{Status: "completed"}}, 400},
		{"delete success", http.MethodDelete, "/api/v1/workouts/1", "", &apiFakeStore{workout: &models.Workout{Status: "draft"}}, 200},
		{"unknown subroute", http.MethodGet, "/api/v1/workouts/1/unknown", "", &apiFakeStore{}, 404},
		{"invalid exercise entry id", http.MethodPost, "/api/v1/workouts/1/exercises/no/sets", `{}`, &apiFakeStore{}, 400},
		{"add exercise bad body", http.MethodPost, "/api/v1/workouts/1/exercises", "{", &apiFakeStore{workout: &models.Workout{Status: "draft"}}, 400},
		{"add exercise missing id", http.MethodPost, "/api/v1/workouts/1/exercises", `{"exercise_id":0}`, &apiFakeStore{workout: &models.Workout{Status: "draft"}}, 400},
		{"add set invalid reps", http.MethodPost, "/api/v1/workouts/1/exercises/2/sets", `{"weight_kg":10,"reps":0}`, &apiFakeStore{workout: &models.Workout{Status: "draft"}}, 400},
		{"add set success", http.MethodPost, "/api/v1/workouts/1/exercises/2/sets", `{"weight_kg":10,"reps":5}`, &apiFakeStore{workout: &models.Workout{Status: "draft"}, set: &models.Set{ID: 3}}, 201},
		{"completed workout cannot modify", http.MethodPost, "/api/v1/workouts/1/exercises", `{"exercise_id":2}`, &apiFakeStore{workout: &models.Workout{Status: "completed"}}, 400},
		{"complete success", http.MethodPost, "/api/v1/workouts/1/complete", "", &apiFakeStore{workout: &models.Workout{ID: 1}}, 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pub := &apiFakePublisher{}
			w := serveWorkout(NewServer(tc.store, pub), tc.method, tc.path, tc.body)
			if w.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", w.Code, tc.want, w.Body.String())
			}
			if tc.name == "complete success" && pub.calls != 1 {
				t.Fatalf("FlushNow calls=%d", pub.calls)
			}
		})
	}
}
func TestRecoverMiddlewareHandlesPanic(t *testing.T) {
	srv := &Server{}
	h := srv.recover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if w.Code != 500 {
		t.Fatalf("status=%d", w.Code)
	}
}

func TestWorkoutAPIAdditionalBranches(t *testing.T) {
	t.Run("unsupported collection methods", func(t *testing.T) {
		for _, path := range []string{"/api/v1/exercises", "/api/v1/workouts"} {
			w := serveWorkout(NewServer(&apiFakeStore{}, nil), http.MethodPatch, path, "")
			if w.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s status=%d", path, w.Code)
			}
		}
	})
	t.Run("health and dashboard method guard", func(t *testing.T) {
		srv := NewServer(&apiFakeStore{}, nil)
		if w := serveWorkout(srv, http.MethodGet, "/health", ""); w.Code != http.StatusOK {
			t.Errorf("health=%d", w.Code)
		}
		if w := serveWorkout(srv, http.MethodPost, "/api/v1/dashboard/overview", ""); w.Code != http.StatusMethodNotAllowed {
			t.Errorf("dashboard=%d", w.Code)
		}
	})
	t.Run("list nil slices are normalized", func(t *testing.T) {
		f := &apiFakeStore{}
		for _, path := range []string{"/api/v1/exercises", "/api/v1/workouts"} {
			if w := serveWorkout(NewServer(f, nil), http.MethodGet, path, ""); w.Code != http.StatusOK {
				t.Errorf("%s status=%d", path, w.Code)
			}
		}
	})
	t.Run("delete get and delete failures", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			store *apiFakeStore
			want  int
		}{
			{"get error", &apiFakeStore{err: errors.New("db read")}, 500},
			{"delete error", &apiFakeStore{workout: &models.Workout{Status: "draft"}, deleteErr: errors.New("db delete")}, 500},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if w := serveWorkout(NewServer(tc.store, nil), http.MethodDelete, "/api/v1/workouts/9", ""); w.Code != tc.want {
					t.Fatalf("status=%d", w.Code)
				}
			})
		}
	})
	t.Run("add exercise store failures", func(t *testing.T) {
		cases := []struct {
			name  string
			store *apiFakeStore
			want  int
		}{
			{"not found", &apiFakeStore{err: storage.ErrNotFound}, 404},
			{"read error", &apiFakeStore{err: errors.New("db read")}, 500},
			{"insert error", &apiFakeStore{workout: &models.Workout{Status: "draft"}, err: errors.New("db insert")}, 500},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				w := serveWorkout(NewServer(tc.store, nil), http.MethodPost, "/api/v1/workouts/9/exercises", `{"exercise_id":2}`)
				if w.Code != tc.want {
					t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
				}
			})
		}
	})
	t.Run("add set validation and storage failures", func(t *testing.T) {
		cases := []struct {
			name, body string
			store      *apiFakeStore
			want       int
		}{
			{"not found", `{}`, &apiFakeStore{err: storage.ErrNotFound}, 404},
			{"read error", `{}`, &apiFakeStore{err: errors.New("db read")}, 500},
			{"completed workout", `{"weight_kg":1,"reps":1}`, &apiFakeStore{workout: &models.Workout{Status: "completed"}}, 400},
			{"bad json", `{`, &apiFakeStore{workout: &models.Workout{Status: "draft"}}, 400},
			{"negative weight", `{"weight_kg":-1,"reps":1}`, &apiFakeStore{workout: &models.Workout{Status: "draft"}}, 400},
			{"insert error", `{"weight_kg":1,"reps":1}`, &apiFakeStore{workout: &models.Workout{Status: "draft"}, err: errors.New("db insert")}, 500},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				w := serveWorkout(NewServer(tc.store, nil), http.MethodPost, "/api/v1/workouts/9/exercises/3/sets", tc.body)
				if w.Code != tc.want {
					t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
				}
			})
		}
	})
	t.Run("complete workout error mapping and nil publisher", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			err  error
			want int
		}{
			{"not found", storage.ErrNotFound, 404}, {"business error", errors.New("empty workout"), 400},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w := serveWorkout(NewServer(&apiFakeStore{err: tc.err}, nil), http.MethodPost, "/api/v1/workouts/9/complete", "")
				if w.Code != tc.want {
					t.Fatalf("status=%d", w.Code)
				}
			})
		}
		f := &apiFakeStore{workout: &models.Workout{ID: 9, Status: "completed"}}
		if w := serveWorkout(NewServer(f, nil), http.MethodPost, "/api/v1/workouts/9/complete", ""); w.Code != 200 {
			t.Fatalf("nil publisher status=%d", w.Code)
		}
	})
	t.Run("invalid and unsupported subroutes", func(t *testing.T) {
		for _, tc := range []struct {
			method, path string
			want         int
		}{
			{http.MethodGet, "/api/v1/workouts/", 404},
			{http.MethodGet, "/api/v1/workouts/abc", 400},
			{http.MethodGet, "/api/v1/workouts/9/complete", 404},
			{http.MethodDelete, "/api/v1/workouts/9/exercises", 404},
		} {
			if w := serveWorkout(NewServer(&apiFakeStore{}, nil), tc.method, tc.path, ""); w.Code != tc.want {
				t.Errorf("%s %s status=%d want=%d", tc.method, tc.path, w.Code, tc.want)
			}
		}
	})
	t.Run("CORS preflight", func(t *testing.T) {
		w := serveWorkout(NewServer(&apiFakeStore{}, nil), http.MethodOptions, "/health", "")
		if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Fatalf("status=%d headers=%v", w.Code, w.Header())
		}
	})
}
