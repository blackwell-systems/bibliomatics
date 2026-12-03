package studio

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
	"github.com/blackwell-systems/bibliomatics/internal/service"
)

func TestJobEndpointAuthority(t *testing.T) {
	_, inspection := fixture(t)
	h, err := New("127.0.0.1:31234", inspection)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewWithJobs(h.host, inspection, nil); err == nil {
		t.Fatal("missing binding accepted")
	}
	request := func(method, path, token, origin, contentType, raw string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://"+h.host+path, strings.NewReader(raw))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", contentType)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	origin := "http://" + h.host
	if w := request("POST", "/api/jobs", h.token, origin, "application/json", `{"action":"list"}`); w.Code != 404 {
		t.Fatal("read-only handler exposed jobs", w.Code)
	}
	calls := 0
	h.jobs = &jobEndpoint{token: strings.Repeat("a", 64), active: make(chan struct{}, 1), dispatch: func(_ context.Context, raw []byte) (service.JobResponse, error) {
		calls++
		req, err := service.DecodeJobRequest(raw)
		if err != nil {
			return service.JobResponse{}, err
		}
		if req.Action != "list" {
			return service.JobResponse{}, operations.ErrDenied
		}
		return service.JobResponse{SchemaVersion: 1, Action: "list", Payload: json.RawMessage(`{"jobs":[]}`)}, nil
	}}
	for _, tc := range []struct {
		method, path, token, origin, mime, body string
		want                                    int
	}{
		{"POST", "/api/jobs", h.token, origin, "application/json", `{"action":"list"}`, 403},
		{"POST", "/api/jobs", h.jobs.token, "", "application/json", `{"action":"list"}`, 403},
		{"POST", "/api/jobs", h.jobs.token, "https://outside.example", "application/json", `{"action":"list"}`, 403},
		{"POST", "/api/query", h.jobs.token, origin, "application/json", `{"operation":"overview"}`, 403},
		{"GET", "/api/jobs", h.jobs.token, origin, "application/json", "", 405},
		{"POST", "/api/jobs?token=secret", h.jobs.token, origin, "application/json", `{"action":"list"}`, 404},
		{"POST", "/api/jobs", h.jobs.token, origin, "text/plain", `{"action":"list"}`, 415},
		{"POST", "/api/jobs", h.jobs.token, origin, "application/json", strings.Repeat(" ", service.MaxJobRequestBytes+1), 413},
	} {
		w := request(tc.method, tc.path, tc.token, tc.origin, tc.mime, tc.body)
		if w.Code != tc.want || w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal(tc, w.Code, w.Body.String())
		}
	}
	if calls != 0 || strings.Contains(h.LaunchURL(), h.jobs.token) {
		t.Fatal("unauthorized dispatch or leaked token", calls)
	}
	h.jobs.active <- struct{}{}
	if w := request("POST", "/api/jobs", h.jobs.token, origin, "application/json", `{"action":"list"}`); w.Code != 429 {
		t.Fatal(w.Code)
	}
	<-h.jobs.active
	if w := request("POST", "/api/jobs", h.jobs.token, origin, "application/json", `{"action":"list"}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"jobs":[]`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("POST", "/api/jobs", h.jobs.token, origin, "application/json", `{"action":"cancel","id":"`+strings.Repeat("a", 32)+`"}`); w.Code != 403 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("POST", "/api/jobs", h.jobs.token, origin, "application/json", `{"action":"list","action":"list"}`); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
}
