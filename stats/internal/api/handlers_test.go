package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthEndpoint(t *testing.T) {
	res := httptest.NewRecorder()
	New(nil, nil).Handler().ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/health", nil))
	if res.Code != http.StatusOK || res.Body.String() != "{\"status\":\"ok\"}\n" {
		t.Fatalf("health response: status=%d body=%q", res.Code, res.Body.String())
	}
}

func TestStatsEndpointsRejectUnsupportedMethods(t *testing.T) {
	srv := New(nil, nil)
	paths := []string{"/api/v1/stats/overview", "/api/v1/stats/records", "/api/v1/stats/history", "/api/v1/stats/exercises/3/progress"}
	for _, path := range paths {
		res := httptest.NewRecorder()
		srv.Handler().ServeHTTP(res, httptest.NewRequest(http.MethodPost, path, nil))
		if res.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s status=%d, want 405", path, res.Code)
		}
	}
}

func TestProgressRejectsInvalidPath(t *testing.T) {
	res := httptest.NewRecorder()
	New(nil, nil).Handler().ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/stats/exercises/not-progress", nil))
	if res.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404", res.Code)
	}
}

func TestCORSPreflight(t *testing.T) {
	res := httptest.NewRecorder()
	New(nil, nil).Handler().ServeHTTP(res, httptest.NewRequest(http.MethodOptions, "/health", nil))
	if res.Code != http.StatusNoContent || res.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("preflight status=%d headers=%v", res.Code, res.Header())
	}
}

func TestSwaggerUI(t *testing.T) {
	res := httptest.NewRecorder()
	New(nil, nil).Handler().ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/swagger/", nil))
	if res.Code != http.StatusOK || res.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("swagger response: status=%d content-type=%q", res.Code, res.Header().Get("Content-Type"))
	}
}
