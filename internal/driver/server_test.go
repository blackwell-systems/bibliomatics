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
	s, err := StartServer(14999, doc, viewer)
	if err != nil {
		t.Skip("port unavailable:", err)
	}
	defer s.Close()
	release, err := s.addOverlay(map[string][]byte{"css/theme.css": []byte("a{}")})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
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

func TestSharedServerOverlaysAndEntries(t *testing.T) {
	doc, viewer := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(doc, "a.css"), []byte("disk"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := StartServer(14998, doc, viewer)
	if err != nil {
		t.Skip("port unavailable:", err)
	}
	defer s.Close()
	get := func() string {
		resp, err := http.Get("http://localhost:14998/vivliostyle/a.css")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	first, err := s.addOverlay(map[string][]byte{"./a.css": []byte("one")})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.addOverlay(map[string][]byte{"a.css": []byte("one")})
	if err != nil {
		t.Fatal("the same bytes may be overlaid twice:", err)
	}
	if _, err := s.addOverlay(map[string][]byte{"a.css": []byte("two")}); err == nil {
		t.Fatal("a conflicting concurrent overlay was accepted")
	}
	first()
	if got := get(); got != "one" {
		t.Fatalf("after one release: %q", got)
	}
	second()
	if got := get(); got != "disk" {
		t.Fatalf("after both releases: %q", got)
	}
	if err := s.accepts(filepath.Join(s.DocumentDir(), "unit-1.html"), 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.accepts(filepath.Join(s.DocumentDir(), "unit-2.html"), 14998, viewer); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []error{
		s.accepts(filepath.Join(s.DocumentDir(), "sub", "unit.html"), 0, ""),
		s.accepts(filepath.Join(s.DocumentDir(), "unit.html"), 14997, ""),
		s.accepts(filepath.Join(s.DocumentDir(), "unit.html"), 0, doc),
	} {
		if bad == nil {
			t.Fatal("a mismatched render was accepted")
		}
	}
}
