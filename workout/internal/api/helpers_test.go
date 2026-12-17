package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestSplitPath(t *testing.T) {
	got := splitPath("/42/exercises/7/sets/")
	want := []string{"42", "exercises", "7", "sets"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("splitPath() = %#v, want %#v", got, want)
	}
	if got := splitPath("///"); len(got) != 0 {
		t.Fatalf("splitPath of separators = %#v, want empty", got)
	}
}

func TestWriteJSONAndWriteErr(t *testing.T) {
	res := httptest.NewRecorder()
	writeJSON(res, http.StatusCreated, map[string]string{"status": "created"})
	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d", res.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "created" {
		t.Fatalf("body = %#v", body)
	}

	res = httptest.NewRecorder()
	writeErr(res, http.StatusBadRequest, "invalid input")
	if res.Code != http.StatusBadRequest {
		t.Fatalf("error status = %d", res.Code)
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["error"] != "invalid input" || body["message"] != "invalid input" {
		t.Fatalf("error body = %#v", body)
	}
}

func TestCORS(t *testing.T) {
	srv := &Server{}
	called := false
	h := srv.cors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	res := httptest.NewRecorder()
	h.ServeHTTP(res, httptest.NewRequest(http.MethodOptions, "/", nil))
	if res.Code != http.StatusNoContent || called {
		t.Fatalf("OPTIONS status=%d next called=%v", res.Code, called)
	}
	if res.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("CORS origin header was not set")
	}
	res = httptest.NewRecorder()
	h.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/", nil))
	if !called {
		t.Fatal("next handler was not called")
	}
}
