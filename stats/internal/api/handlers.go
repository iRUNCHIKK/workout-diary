package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/workout-diary/stats/internal/storage"
)

// DefaultUserID — единственный пользователь (совпадает с workout user_id = 1).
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
	store StatsStore
	cache StatsCache
	mux   *http.ServeMux
}

func New(store StatsStore, cache StatsCache) *Server {
	s := &Server{store: store, cache: cache, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("PANIC %s %s: %v", r.Method, r.URL.Path, rec)
				writeErr(w, 500, "internal server error")
			}
		}()
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) routes() {
	s.mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})
	s.mux.HandleFunc("/swagger/", s.swaggerUI)
	s.mux.HandleFunc("/swagger/openapi.json", s.openapi)

	s.mux.HandleFunc("/api/v1/stats/overview", s.overview)
	s.mux.HandleFunc("/api/v1/stats/records", s.records)
	s.mux.HandleFunc("/api/v1/stats/history", s.history)
	s.mux.HandleFunc("/api/v1/stats/exercises/", s.progress)
}

func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	uid := DefaultUserID
	if o, err := s.cache.GetOverview(r.Context(), uid); err == nil && o != nil {
		w.Header().Set("X-Cache", "HIT")
		writeJSON(w, 200, o)
		return
	}
	o, err := s.store.GetOverview(r.Context(), uid)
	if err != nil {
		log.Printf("overview: %v", err)
		writeErr(w, 500, err.Error())
		return
	}
	_ = s.cache.SetOverview(r.Context(), uid, o)
	w.Header().Set("X-Cache", "MISS")
	writeJSON(w, 200, o)
}

func (s *Server) records(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	uid := DefaultUserID
	if rec, err := s.cache.GetRecords(r.Context(), uid); err == nil && rec != nil {
		w.Header().Set("X-Cache", "HIT")
		writeJSON(w, 200, map[string]interface{}{"records": rec})
		return
	}
	rec, err := s.store.GetRecords(r.Context(), uid)
	if err != nil {
		log.Printf("records: %v", err)
		writeErr(w, 500, err.Error())
		return
	}
	_ = s.cache.SetRecords(r.Context(), uid, rec)
	w.Header().Set("X-Cache", "MISS")
	writeJSON(w, 200, map[string]interface{}{"records": rec})
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	uid := DefaultUserID
	list, err := s.store.GetHistory(r.Context(), uid)
	if err != nil {
		log.Printf("history: %v", err)
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]interface{}{"workouts": list})
}

func (s *Server) progress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	// /api/v1/stats/exercises/{exerciseId}/progress
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/stats/exercises/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) != 2 || parts[1] != "progress" || parts[0] == "" {
		writeErr(w, 404, "use /api/v1/stats/exercises/{exerciseId}/progress")
		return
	}
	eid := parts[0]
	uid := DefaultUserID
	pts, name, err := s.store.GetProgress(r.Context(), uid, eid)
	if err != nil {
		log.Printf("progress: %v", err)
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]interface{}{
		"exercise_id":   eid,
		"exercise_name": name,
		"points":        pts,
	})
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg, "message": msg})
}

func (s *Server) swaggerUI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><title>Stats API — Swagger</title>
<link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css"></head>
<body><div id="swagger-ui"></div>
<script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
<script>SwaggerUIBundle({url:'/swagger/openapi.json',dom_id:'#swagger-ui'})</script>
</body></html>`))
}

func (s *Server) openapi(w http.ResponseWriter, r *http.Request) {
	for _, p := range []string{"/app/docs/openapi.json", "docs/openapi.json"} {
		if b, err := os.ReadFile(p); err == nil {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(b)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"openapi":"3.0.3","info":{"title":"Stats API","version":"1.0.0"},"paths":{}}`))
}
