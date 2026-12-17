package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/workout-diary/stats/internal/storage"
)

type apiStatsStoreFake struct {
	overview *storage.Overview
	records  []storage.Record
	history  []storage.Summary
	points   []storage.ProgressPoint
	name     string
	err      error
}

func (f *apiStatsStoreFake) GetOverview(context.Context, string) (*storage.Overview, error) {
	return f.overview, f.err
}
func (f *apiStatsStoreFake) GetRecords(context.Context, string) ([]storage.Record, error) {
	return f.records, f.err
}
func (f *apiStatsStoreFake) GetHistory(context.Context, string) ([]storage.Summary, error) {
	return f.history, f.err
}
func (f *apiStatsStoreFake) GetProgress(context.Context, string, string) ([]storage.ProgressPoint, string, error) {
	return f.points, f.name, f.err
}

type apiStatsCacheFake struct {
	overview                  *storage.Overview
	records                   []storage.Record
	getErr                    error
	setErr                    error
	overviewSets, recordsSets int
}

func (f *apiStatsCacheFake) GetOverview(context.Context, string) (*storage.Overview, error) {
	return f.overview, f.getErr
}
func (f *apiStatsCacheFake) SetOverview(_ context.Context, _ string, o *storage.Overview) error {
	f.overviewSets++
	f.overview = o
	return f.setErr
}
func (f *apiStatsCacheFake) GetRecords(context.Context, string) ([]storage.Record, error) {
	return f.records, f.getErr
}
func (f *apiStatsCacheFake) SetRecords(_ context.Context, _ string, r []storage.Record) error {
	f.recordsSets++
	f.records = r
	return f.setErr
}
func serveStats(s *Server, method, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(""))
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestOverviewCacheHitAndMiss(t *testing.T) {
	cached := &storage.Overview{UserID: "1", TotalWorkouts: 9}
	t.Run("hit", func(t *testing.T) {
		c := &apiStatsCacheFake{overview: cached}
		w := serveStats(New(&apiStatsStoreFake{}, c), http.MethodGet, "/api/v1/stats/overview")
		if w.Code != 200 || w.Header().Get("X-Cache") != "HIT" {
			t.Fatalf("status=%d cache=%q", w.Code, w.Header().Get("X-Cache"))
		}
	})
	t.Run("miss", func(t *testing.T) {
		st := &apiStatsStoreFake{overview: cached}
		c := &apiStatsCacheFake{getErr: errors.New("miss")}
		w := serveStats(New(st, c), http.MethodGet, "/api/v1/stats/overview")
		if w.Code != 200 || w.Header().Get("X-Cache") != "MISS" || c.overviewSets != 1 {
			t.Fatalf("status=%d cache=%q sets=%d", w.Code, w.Header().Get("X-Cache"), c.overviewSets)
		}
	})
	t.Run("storage error", func(t *testing.T) {
		w := serveStats(New(&apiStatsStoreFake{err: errors.New("db")}, &apiStatsCacheFake{getErr: errors.New("miss")}), http.MethodGet, "/api/v1/stats/overview")
		if w.Code != 500 {
			t.Fatalf("status=%d", w.Code)
		}
	})
}
func TestRecordsCacheHitAndMiss(t *testing.T) {
	records := []storage.Record{{ExerciseID: "3", ExerciseName: "Squat", Value: 100}}
	t.Run("hit", func(t *testing.T) {
		c := &apiStatsCacheFake{records: records}
		w := serveStats(New(&apiStatsStoreFake{}, c), http.MethodGet, "/api/v1/stats/records")
		if w.Code != 200 || w.Header().Get("X-Cache") != "HIT" {
			t.Fatalf("status=%d cache=%q", w.Code, w.Header().Get("X-Cache"))
		}
	})
	t.Run("miss", func(t *testing.T) {
		c := &apiStatsCacheFake{getErr: errors.New("miss")}
		w := serveStats(New(&apiStatsStoreFake{records: records}, c), http.MethodGet, "/api/v1/stats/records")
		if w.Code != 200 || c.recordsSets != 1 {
			t.Fatalf("status=%d sets=%d", w.Code, c.recordsSets)
		}
	})
	t.Run("storage error", func(t *testing.T) {
		w := serveStats(New(&apiStatsStoreFake{err: errors.New("db")}, &apiStatsCacheFake{getErr: errors.New("miss")}), http.MethodGet, "/api/v1/stats/records")
		if w.Code != 500 {
			t.Fatalf("status=%d", w.Code)
		}
	})
}
func TestHistoryAndProgress(t *testing.T) {
	t.Run("history success", func(t *testing.T) {
		w := serveStats(New(&apiStatsStoreFake{history: []storage.Summary{{WorkoutID: "1"}}}, nil), http.MethodGet, "/api/v1/stats/history")
		if w.Code != 200 {
			t.Fatalf("status=%d", w.Code)
		}
	})
	t.Run("history error", func(t *testing.T) {
		w := serveStats(New(&apiStatsStoreFake{err: errors.New("db")}, nil), http.MethodGet, "/api/v1/stats/history")
		if w.Code != 500 {
			t.Fatalf("status=%d", w.Code)
		}
	})
	t.Run("progress success", func(t *testing.T) {
		w := serveStats(New(&apiStatsStoreFake{points: []storage.ProgressPoint{{WorkoutID: "2", CompletedAt: time.Now()}}, name: "Squat"}, nil), http.MethodGet, "/api/v1/stats/exercises/3/progress")
		if w.Code != 200 || !strings.Contains(w.Body.String(), "Squat") {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
	})
	t.Run("progress error", func(t *testing.T) {
		w := serveStats(New(&apiStatsStoreFake{err: errors.New("db")}, nil), http.MethodGet, "/api/v1/stats/exercises/3/progress")
		if w.Code != 500 {
			t.Fatalf("status=%d", w.Code)
		}
	})
}
func TestOpenAPIEndpointFallback(t *testing.T) {
	w := serveStats(New(nil, nil), http.MethodGet, "/swagger/openapi.json")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "openapi") {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestCacheWriteFailuresDoNotBreakStatsResponses(t *testing.T) {
	t.Run("overview cache write failure", func(t *testing.T) {
		store := &apiStatsStoreFake{overview: &storage.Overview{UserID: "1", TotalWorkouts: 2}}
		cache := &apiStatsCacheFake{getErr: errors.New("cache miss"), setErr: errors.New("redis write failed")}
		w := serveStats(New(store, cache), http.MethodGet, "/api/v1/stats/overview")
		if w.Code != http.StatusOK || w.Header().Get("X-Cache") != "MISS" {
			t.Fatalf("status=%d cache=%q", w.Code, w.Header().Get("X-Cache"))
		}
	})
	t.Run("records cache write failure", func(t *testing.T) {
		store := &apiStatsStoreFake{records: []storage.Record{{ExerciseID: "e1", ExerciseName: "Squat"}}}
		cache := &apiStatsCacheFake{getErr: errors.New("cache miss"), setErr: errors.New("redis write failed")}
		w := serveStats(New(store, cache), http.MethodGet, "/api/v1/stats/records")
		if w.Code != http.StatusOK || w.Header().Get("X-Cache") != "MISS" {
			t.Fatalf("status=%d cache=%q", w.Code, w.Header().Get("X-Cache"))
		}
	})
}
