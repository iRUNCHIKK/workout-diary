package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	statsv1 "github.com/workout-diary/workout/internal/clients/statsv1"
	"github.com/workout-diary/workout/internal/models"
	"github.com/workout-diary/workout/internal/storage"
)

// DefaultUserID — единственный пользователь (id = 1).
const DefaultUserID int64 = 1

type StatsOverviewClient interface {
	GetOverview(context.Context) (*statsv1.OverviewResponse, error)
}

type WorkoutStore interface {
	ListExercises(context.Context) ([]models.Exercise, error)
	CreateExercise(context.Context, string, string, string) (*models.Exercise, error)
	ListWorkouts(context.Context, int64) ([]models.Workout, error)
	CreateWorkout(context.Context, int64, string, string, time.Time) (*models.Workout, error)
	GetWorkout(context.Context, int64) (*models.Workout, error)
	DeleteWorkout(context.Context, int64) error
	AddExercise(context.Context, int64, int64, int) (*models.WorkoutExercise, error)
	AddSet(context.Context, int64, int, float64, int, string) (*models.Set, error)
	CompleteWorkoutWithOutbox(context.Context, int64, int64) (*models.Workout, error)
}

type EventPublisher interface{ FlushNow(context.Context) }

type Server struct {
	store       WorkoutStore
	pub         EventPublisher
	statsClient StatsOverviewClient
	mux         *http.ServeMux
}

func NewServer(store WorkoutStore, pub EventPublisher, statsClients ...StatsOverviewClient) *Server {
	s := &Server{store: store, pub: pub, mux: http.NewServeMux()}
	if len(statsClients) > 0 {
		s.statsClient = statsClients[0]
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.recover(s.cors(s.mux))
}

func (s *Server) recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("PANIC %s %s: %v", r.Method, r.URL.Path, rec)
				writeErr(w, 500, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) routes() {
	s.mux.HandleFunc("/health", method(http.MethodGet, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok"})
	}))
	s.mux.HandleFunc("/swagger/", s.swaggerUI)
	s.mux.HandleFunc("/swagger/openapi.json", s.openapiJSON)

	// Агрегирующий endpoint: Workout синхронно запрашивает сводную статистику у Stats по gRPC.
	s.mux.HandleFunc("/api/v1/dashboard/overview", method(http.MethodGet, s.getDashboardOverview))

	s.mux.HandleFunc("/api/v1/exercises", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			s.listExercises(w, r)
		case http.MethodPost:
			s.createExercise(w, r)
		default:
			writeErr(w, 405, "method not allowed")
		}
	})

	s.mux.HandleFunc("/api/v1/workouts", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			s.listWorkouts(w, r)
		case http.MethodPost:
			s.createWorkout(w, r)
		default:
			writeErr(w, 405, "method not allowed")
		}
	})

	// Path-based: /api/v1/workouts/{id}/...
	s.mux.HandleFunc("/api/v1/workouts/", s.workoutSubroutes)
}

func method(m string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != m {
			writeErr(w, 405, "method not allowed")
			return
		}
		h(w, r)
	}
}

// workoutSubroutes handles:
//
//	DELETE /api/v1/workouts/{id}
//	POST   /api/v1/workouts/{id}/exercises
//	POST   /api/v1/workouts/{id}/exercises/{weId}/sets
//	POST   /api/v1/workouts/{id}/complete
func (s *Server) workoutSubroutes(w http.ResponseWriter, r *http.Request) {
	// path after /api/v1/workouts/
	rest := r.URL.Path[len("/api/v1/workouts/"):]
	if rest == "" {
		writeErr(w, 404, "not found")
		return
	}

	parts := splitPath(rest)
	if len(parts) == 0 {
		writeErr(w, 404, "not found")
		return
	}

	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "bad workout id")
		return
	}

	// DELETE /api/v1/workouts/{id}
	if len(parts) == 1 && r.Method == http.MethodDelete {
		s.deleteWorkout(w, r, id)
		return
	}

	// POST /api/v1/workouts/{id}/complete
	if len(parts) == 2 && parts[1] == "complete" && r.Method == http.MethodPost {
		s.completeWorkout(w, r, id)
		return
	}

	// POST /api/v1/workouts/{id}/exercises
	if len(parts) == 2 && parts[1] == "exercises" && r.Method == http.MethodPost {
		s.addExercise(w, r, id)
		return
	}

	// POST /api/v1/workouts/{id}/exercises/{weId}/sets
	if len(parts) == 4 && parts[1] == "exercises" && parts[3] == "sets" && r.Method == http.MethodPost {
		weID, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil || weID <= 0 {
			writeErr(w, 400, "bad exercise entry id")
			return
		}
		s.addSet(w, r, id, weID)
		return
	}

	writeErr(w, 404, "not found")
}

func splitPath(p string) []string {
	var parts []string
	cur := ""
	for i := 0; i < len(p); i++ {
		if p[i] == '/' {
			if cur != "" {
				parts = append(parts, cur)
				cur = ""
			}
			continue
		}
		cur += string(p[i])
	}
	if cur != "" {
		parts = append(parts, cur)
	}
	return parts
}

func (s *Server) getDashboardOverview(w http.ResponseWriter, r *http.Request) {
	if s.statsClient == nil {
		writeErr(w, http.StatusServiceUnavailable, "stats gRPC client is not configured")
		return
	}
	result, err := s.statsClient.GetOverview(r.Context())
	if err != nil {
		log.Printf("stats gRPC GetOverview: %v", err)
		writeErr(w, http.StatusBadGateway, "stats service is unavailable")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) listExercises(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListExercises(r.Context())
	if err != nil {
		log.Printf("listExercises: %v", err)
		writeErr(w, 500, err.Error())
		return
	}
	if list == nil {
		list = []models.Exercise{}
	}
	writeJSON(w, 200, map[string]interface{}{"exercises": list})
}

func (s *Server) createExercise(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		MuscleGroup string `json:"muscle_group"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "invalid json")
		return
	}
	if body.Name == "" || body.MuscleGroup == "" {
		writeErr(w, 400, "name and muscle_group required")
		return
	}
	e, err := s.store.CreateExercise(r.Context(), body.Name, body.MuscleGroup, body.Description)
	if err != nil {
		log.Printf("createExercise: %v", err)
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, e)
}

func (s *Server) listWorkouts(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListWorkouts(r.Context(), DefaultUserID)
	if err != nil {
		log.Printf("listWorkouts: %v", err)
		writeErr(w, 500, err.Error())
		return
	}
	if list == nil {
		list = []models.Workout{}
	}
	writeJSON(w, 200, map[string]interface{}{"workouts": list})
}

func (s *Server) createWorkout(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "invalid json body, expected {\"title\":\"...\"}")
		return
	}
	if body.Title == "" {
		writeErr(w, 400, "title required")
		return
	}
	wo, err := s.store.CreateWorkout(r.Context(), DefaultUserID, body.Title, body.Description, time.Now().UTC())
	if err != nil {
		log.Printf("createWorkout: %v", err)
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, wo)
}

func (s *Server) deleteWorkout(w http.ResponseWriter, r *http.Request, id int64) {
	wo, err := s.store.GetWorkout(r.Context(), id)
	if err != nil {
		if err == storage.ErrNotFound {
			writeErr(w, 404, "not found")
			return
		}
		log.Printf("deleteWorkout get: %v", err)
		writeErr(w, 500, err.Error())
		return
	}
	if wo.Status == "completed" {
		writeErr(w, 400, "cannot delete completed workout")
		return
	}
	if err := s.store.DeleteWorkout(r.Context(), id); err != nil {
		log.Printf("deleteWorkout: %v", err)
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"status": "deleted"})
}

func (s *Server) addExercise(w http.ResponseWriter, r *http.Request, wid int64) {
	wo, err := s.store.GetWorkout(r.Context(), wid)
	if err != nil {
		if err == storage.ErrNotFound {
			writeErr(w, 404, "workout not found")
			return
		}
		log.Printf("addExercise get: %v", err)
		writeErr(w, 500, err.Error())
		return
	}
	if wo.Status == "completed" {
		writeErr(w, 400, "cannot modify completed workout")
		return
	}
	var body struct {
		ExerciseID int64 `json:"exercise_id"`
		Position   int   `json:"position"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "invalid json")
		return
	}
	if body.ExerciseID <= 0 {
		writeErr(w, 400, "exercise_id required (integer, e.g. 1)")
		return
	}
	we, err := s.store.AddExercise(r.Context(), wid, body.ExerciseID, body.Position)
	if err != nil {
		log.Printf("addExercise: %v", err)
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, we)
}

func (s *Server) addSet(w http.ResponseWriter, r *http.Request, wid, weID int64) {
	wo, err := s.store.GetWorkout(r.Context(), wid)
	if err != nil {
		if err == storage.ErrNotFound {
			writeErr(w, 404, "workout not found")
			return
		}
		log.Printf("addSet get: %v", err)
		writeErr(w, 500, err.Error())
		return
	}
	if wo.Status == "completed" {
		writeErr(w, 400, "cannot modify completed workout")
		return
	}
	var body struct {
		SetNumber int     `json:"set_number"`
		WeightKg  float64 `json:"weight_kg"`
		Reps      int     `json:"reps"`
		Comment   string  `json:"comment"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "invalid json")
		return
	}
	if body.WeightKg < 0 || body.Reps <= 0 {
		writeErr(w, 400, "weight_kg >= 0, reps > 0")
		return
	}
	if body.SetNumber <= 0 {
		body.SetNumber = 1
	}
	st, err := s.store.AddSet(r.Context(), weID, body.SetNumber, body.WeightKg, body.Reps, body.Comment)
	if err != nil {
		log.Printf("addSet: %v", err)
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, st)
}

func (s *Server) completeWorkout(w http.ResponseWriter, r *http.Request, wid int64) {
	wo, err := s.store.CompleteWorkoutWithOutbox(r.Context(), wid, DefaultUserID)
	if err != nil {
		log.Printf("completeWorkout: %v", err)
		if err == storage.ErrNotFound {
			writeErr(w, 404, "not found")
			return
		}
		writeErr(w, 400, err.Error())
		return
	}
	// Сразу публикуем outbox в Kafka (не ждём тикер)
	if s.pub != nil {
		s.pub.FlushNow(r.Context())
	}
	writeJSON(w, 200, wo)
}
