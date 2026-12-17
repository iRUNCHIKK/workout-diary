package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
)

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg, "message": msg})
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) swaggerUI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!DOCTYPE html>
<html>
<head>
  <title>Workout API — Swagger</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
</head>
<body>
<div id="swagger-ui"></div>
<script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
<script>
  SwaggerUIBundle({ url: '/swagger/openapi.json', dom_id: '#swagger-ui' });
</script>
</body>
</html>`))
}

func (s *Server) openapiJSON(w http.ResponseWriter, r *http.Request) {
	candidates := []string{
		"/app/docs/openapi.json",
		"docs/openapi.json",
		filepath.Join(filepath.Dir(os.Args[0]), "docs/openapi.json"),
	}
	for _, p := range candidates {
		if b, err := os.ReadFile(p); err == nil {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(b)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(embeddedOpenAPI))
}

const embeddedOpenAPI = `{
  "openapi": "3.0.3",
  "info": {
    "title": "Workout Service API",
    "description": "Дневник тренировок (однопользовательский режим). ID — целые числа. Авторизация не нужна.",
    "version": "1.0.0"
  },
  "servers": [{"url": "http://localhost:8082"}],
  "paths": {
    "/api/v1/dashboard/overview": {"get": {"summary": "Получить сводную статистику через синхронный gRPC-вызов Stats Service", "responses": {"200": {"description": "OK"}, "502": {"description": "Stats Service unavailable"}}}},
    "/api/v1/exercises": {
      "get": {"summary": "Список упражнений", "responses": {"200": {"description": "OK"}}},
      "post": {
        "summary": "Создать упражнение",
        "requestBody": {"content": {"application/json": {"schema": {"type": "object", "properties": {
          "name": {"type": "string"}, "muscle_group": {"type": "string"}, "description": {"type": "string"}
        }}}}},
        "responses": {"201": {"description": "Created"}}
      }
    },
    "/api/v1/workouts": {
      "get": {"summary": "Список тренировок", "responses": {"200": {"description": "OK"}}},
      "post": {
        "summary": "Создать тренировку",
        "requestBody": {"content": {"application/json": {"schema": {"type": "object", "properties": {
          "title": {"type": "string", "example": "Тренировка A"}, "description": {"type": "string"}
        }, "required": ["title"]}}}},
        "responses": {"201": {"description": "Created"}}
      }
    },
    "/api/v1/workouts/{id}": {
      "delete": {
        "summary": "Удалить (только draft)",
        "parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "integer", "example": 1}}],
        "responses": {"200": {"description": "OK"}}
      }
    },
    "/api/v1/workouts/{id}/exercises": {
      "post": {
        "summary": "Добавить упражнение",
        "parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "integer", "example": 1}}],
        "requestBody": {"content": {"application/json": {"schema": {"type": "object", "properties": {
          "exercise_id": {"type": "integer", "example": 2}, "position": {"type": "integer", "example": 1}
        }, "required": ["exercise_id"]}}}},
        "responses": {"201": {"description": "Created"}}
      }
    },
    "/api/v1/workouts/{id}/exercises/{weId}/sets": {
      "post": {
        "summary": "Добавить подход",
        "parameters": [
          {"name": "id", "in": "path", "required": true, "schema": {"type": "integer", "example": 1}},
          {"name": "weId", "in": "path", "required": true, "schema": {"type": "integer", "example": 1}}
        ],
        "requestBody": {"content": {"application/json": {"schema": {"type": "object", "properties": {
          "set_number": {"type": "integer", "example": 1},
          "weight_kg": {"type": "number", "example": 80},
          "reps": {"type": "integer", "example": 8},
          "comment": {"type": "string"}
        }, "required": ["reps"]}}}},
        "responses": {"201": {"description": "Created"}}
      }
    },
    "/api/v1/workouts/{id}/complete": {
      "post": {
        "summary": "Завершить тренировку",
        "parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "integer", "example": 1}}],
        "responses": {"200": {"description": "OK"}}
      }
    }
  }
}`
