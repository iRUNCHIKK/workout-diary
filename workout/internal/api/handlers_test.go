package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	statsv1 "github.com/workout-diary/workout/internal/clients/statsv1"
)

type fakeStatsClient struct {
	response *statsv1.OverviewResponse
	err      error
	calls    int
}

func (f *fakeStatsClient) GetOverview(context.Context) (*statsv1.OverviewResponse, error) {
	f.calls++
	return f.response, f.err
}

func TestDashboardOverviewCallsStatsSynchronously(t *testing.T) {
	client := &fakeStatsClient{response: &statsv1.OverviewResponse{TotalWorkouts: 7, TotalSets: 21}}
	srv := NewServer(nil, nil, client)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/overview", nil)
	res := httptest.NewRecorder()
	srv.Handler().ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", res.Code, res.Body.String())
	}
	if client.calls != 1 {
		t.Fatalf("Stats gRPC client called %d times, want 1", client.calls)
	}
	if got := res.Body.String(); !containsAll(got, `"total_workouts":7`, `"total_sets":21`) {
		t.Fatalf("response does not contain expected overview: %s", got)
	}
}

func TestDashboardOverviewReturnsBadGatewayOnGRPCError(t *testing.T) {
	srv := NewServer(nil, nil, &fakeStatsClient{err: errors.New("connection refused")})
	res := httptest.NewRecorder()
	srv.Handler().ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/overview", nil))
	if res.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadGateway)
	}
}

func TestDashboardOverviewRequiresGRPCClient(t *testing.T) {
	srv := NewServer(nil, nil)
	res := httptest.NewRecorder()
	srv.Handler().ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/overview", nil))
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusServiceUnavailable)
	}
}

func containsAll(value string, fragments ...string) bool {
	for _, fragment := range fragments {
		if !strings.Contains(value, fragment) {
			return false
		}
	}
	return true
}
