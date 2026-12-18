package driver

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestServerServesWithoutValidators(t *testing.T) {
	doc, viewer := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(doc, "book.html"), []byte("<p>one</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(viewer, "index.html"), []byte("viewer"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := startServer(14999, doc, viewer, map[string][]byte{"css/theme.css": []byte("a{}")})
	if err != nil {
		t.Skip("port unavailable:", err)
	}
	defer s.close()
	resp, err := http.Get("http://localhost:14999/vivliostyle/book.html")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "<p>one</p>" || resp.Header.Get("Last-Modified") != "" || resp.Header.Get("ETag") != "" ||
		resp.Header.Get("Cache-Control") != "no-store" || resp.Header.Get("Content-Type") != "text/html;charset=utf-8" {
		t.Fatalf("%q %v", body, resp.Header)
	}
	for _, path := range []string{"/vivliostyle/../secret", "/vivliostyle/missing.html", "/other/book.html"} {
		resp, err := http.Get("http://localhost:14999" + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: %d", path, resp.StatusCode)
		}
	}
	resp, err = http.Get("http://localhost:14999/vivliostyle/css/theme.css")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "a{}" || resp.Header.Get("Content-Type") != "text/css" {
		t.Fatalf("overlay: %q %v", body, resp.Header)
	}
	resp, err = http.Get("http://localhost:14999/__vivliostyle-viewer/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "viewer" {
		t.Fatalf("viewer index: %q", body)
	}
}
