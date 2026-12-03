package studio

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/technical-book-toolkit/internal/evidence"
	"github.com/blackwell-systems/technical-book-toolkit/internal/service"
	"github.com/blackwell-systems/technical-book-toolkit/internal/workspace"
)

func TestStudioFixtureProcess(t *testing.T) {
	for i, arg := range os.Args {
		if arg != "--" || i+2 != len(os.Args) {
			continue
		}
		dir := os.Args[i+1]
		if err := os.Mkdir(dir, 0700); err != nil {
			os.Exit(10)
		}
		const snapshot = `{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"fixture","version":"1"},"includes":[],"anchors":["first"],"inline":[],"nodes":[{"kind":"section","id":"first","title":"First","path":"book.adoc","line":1},{"kind":"paragraph","parent":0,"attributes":{"prose_source":"<script>alert(1)</script> literal"}}]}`
		if err := os.WriteFile(filepath.Join(dir, "document.json"), []byte(snapshot), 0600); err != nil {
			os.Exit(11)
		}
		os.Exit(0)
	}
}

func fixture(t *testing.T) (workspace.Root, *service.Inspection) {
	t.Helper()
	root, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	plan := evidence.Plan{SchemaVersion: 1, Edition: "light", Command: []string{exe, "-test.run=^TestStudioFixtureProcess$", "--", "{output}"}, Inputs: []string{"book.adoc"}, Required: []string{"document.json"}}
	data, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string][]byte{"plan.json": data, "book.adoc": []byte("fixture")} {
		if err := os.WriteFile(filepath.Join(string(root), name), value, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := service.Bind(service.Binding{Root: string(root), Plan: "plan.json", Run: "run", Edition: "light", Capabilities: service.AllReadCapabilities})
	if err != nil {
		t.Fatal(err)
	}
	return root, s
}

func TestStudioSecurity(t *testing.T) {
	_, inspection := fixture(t)
	const host = "127.0.0.1:31234"
	h, err := New(host, inspection)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New("0.0.0.0:31234", inspection); err == nil {
		t.Fatal("accepted non-loopback endpoint")
	}
	other, err := New(host, inspection)
	if err != nil || h.token == other.token || len(h.token) != 64 {
		t.Fatal("credential generation failed", err)
	}
	calls := 0
	h.query = func(ctx context.Context, req service.QueryRequest) (service.QueryResult, error) {
		calls++
		return inspection.Query(ctx, req)
	}
	for _, tc := range []struct {
		name, method, path, origin, auth, contentType, body string
		want                                                int
	}{
		{"unauthorized", "POST", "/api/query", "http://" + host, "", "application/json", `{"operation":"overview"}`, 403},
		{"cross-origin", "POST", "/api/query", "https://outside.example", "Bearer " + h.token, "application/json", `{"operation":"overview"}`, 403},
		{"missing-origin", "POST", "/api/query", "", "Bearer " + h.token, "application/json", `{"operation":"overview"}`, 403},
		{"get-api", "GET", "/api/query", "", "", "", "", 405},
		{"preflight", "OPTIONS", "/api/query", "http://" + host, "", "", "", 405},
		{"content-type", "POST", "/api/query", "http://" + host, "Bearer " + h.token, "text/plain", "{}", 415},
		{"traversal", "GET", "/../plan.json", "", "", "", "", 404},
		{"arbitrary-file", "GET", "/book.adoc", "", "", "", "", 404},
		{"query-token", "GET", "/?token=secret", "", "", "", "", 404},
		{"oversized", "POST", "/api/query", "http://" + host, "Bearer " + h.token, "application/json", strings.Repeat(" ", service.MaxQueryRequestBytes+1), 413},
		{"duplicate-field", "POST", "/api/query", "http://" + host, "Bearer " + h.token, "application/json", `{"operation":"overview","operation":"sections"}`, 400},
		{"unknown-field", "POST", "/api/query", "http://" + host, "Bearer " + h.token, "application/json", `{"operation":"overview","root":"/outside"}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "http://"+host+tc.path, strings.NewReader(tc.body))
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Authorization", tc.auth)
			r.Header.Set("Content-Type", tc.contentType)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.want || w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
	r := httptest.NewRequest("GET", "http://outside.example/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 || calls != 0 {
		t.Fatal("unauthorized request reached dispatcher", w.Code, calls)
	}
	for _, path := range []string{"/", "/studio.js", "/studio.css"} {
		r := httptest.NewRequest("GET", "http://"+host+path, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") || strings.Contains(w.Body.String(), h.token) {
			t.Fatal("unsafe static response", path, w.Code)
		}
	}
}

func TestStudioEvidenceParity(t *testing.T) {
	root, inspection := fixture(t)
	h, err := New("127.0.0.1:31234", inspection)
	if err != nil {
		t.Fatal(err)
	}
	query := func(raw string, want int) service.QueryResult {
		t.Helper()
		r := httptest.NewRequest("POST", "http://"+h.host+"/api/query", strings.NewReader(raw))
		r.Header.Set("Origin", "http://"+h.host)
		r.Header.Set("Authorization", "Bearer "+h.token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
		var result service.QueryResult
		if want == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	r := query(`{"operation":"overview"}`, 200)
	if r.Status != "incomplete" {
		t.Fatal(r)
	}
	if _, err := os.Stat(filepath.Join(string(root), "run")); !os.IsNotExist(err) {
		t.Fatal("read created run", err)
	}
	if err := evidence.Run(context.Background(), root, "plan.json", "run", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	r = query(`{"operation":"search","query":"literal"}`, 200)
	if r.Status != "current" || !strings.Contains(string(r.Payload), "literal") {
		t.Fatal(r)
	}
	direct, err := inspection.Query(context.Background(), service.QueryRequest{Operation: "search", Query: "literal"})
	if err != nil || string(r.Payload) != string(direct.Payload) {
		t.Fatal("service parity failure", err)
	}
	query(`{"operation":"run"}`, 400)
	h.active <- struct{}{}
	query(`{"operation":"overview"}`, 429)
	<-h.active
	if err := os.WriteFile(filepath.Join(string(root), "book.adoc"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	r = query(`{"operation":"search","query":"literal"}`, 200)
	if r.Status != "stale" || strings.Contains(string(r.Payload), "literal") || len(r.Artifacts) != 0 {
		t.Fatal("stale content exposed", r)
	}
}
