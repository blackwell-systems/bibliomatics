package driver

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Base paths the Vivliostyle CLI serves under; destination names embed the
// document URL, so they must not change.
const (
	DocumentBase = "/vivliostyle"
	ViewerBase   = "/__vivliostyle-viewer"
)

var contentTypes = map[string]string{
	".html": "text/html;charset=utf-8", ".xhtml": "application/xhtml+xml", ".css": "text/css",
	".js": "text/javascript", ".mjs": "text/javascript", ".json": "application/json", ".svg": "image/svg+xml",
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf", ".map": "application/json",
}

// Server serves one document directory and the viewer's lib directory on
// one port. A Server made with StartServer can be shared by any number of
// renders, sequential or concurrent, of entries in that directory; each
// render's overlay is served only while it runs.
type Server struct {
	srv         *http.Server
	ln          net.Listener
	port        int
	documentDir string
	viewerLib   string

	mu      sync.Mutex
	overlay map[string]*overlayFile
}

type overlayFile struct {
	data []byte
	refs int
}

// StartServer listens on localhost:port and serves documentDir under
// DocumentBase and viewerLib under ViewerBase until Close.
func StartServer(port int, documentDir, viewerLib string) (*Server, error) {
	doc, err := filepath.Abs(documentDir)
	if err != nil {
		return nil, err
	}
	lib, err := filepath.Abs(viewerLib)
	if err != nil {
		return nil, err
	}
	s := &Server{port: port, documentDir: doc, viewerLib: lib, overlay: map[string]*overlayFile{}}
	mux := http.NewServeMux()
	mux.HandleFunc(DocumentBase+"/", func(w http.ResponseWriter, r *http.Request) {
		serveFile(w, r, s.documentDir, strings.TrimPrefix(r.URL.Path, DocumentBase), s.overlaid)
	})
	mux.HandleFunc(ViewerBase+"/", func(w http.ResponseWriter, r *http.Request) {
		serveFile(w, r, s.viewerLib, strings.TrimPrefix(r.URL.Path, ViewerBase), nil)
	})
	ln, err := net.Listen("tcp", fmt.Sprintf("localhost:%d", port))
	if err != nil {
		return nil, err
	}
	s.ln, s.srv = ln, &http.Server{Handler: mux, ReadHeaderTimeout: 30 * time.Second}
	go func() { _ = s.srv.Serve(ln) }()
	return s, nil
}

// Port is the port the server listens on.
func (s *Server) Port() int { return s.port }

// DocumentDir is the absolute document directory the server serves.
func (s *Server) DocumentDir() string { return s.documentDir }

// Close stops the server.
func (s *Server) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = s.srv.Shutdown(ctx)
}

// accepts checks that a render of entry (absolute) with the given port and
// viewer (zero values meaning the server's) can use this server.
func (s *Server) accepts(entry string, port int, viewerLib string) error {
	if filepath.Dir(entry) != s.documentDir {
		return fmt.Errorf("entry %s is not in the server's document directory %s", entry, s.documentDir)
	}
	if port != 0 && port != s.port {
		return fmt.Errorf("render port %d differs from the server's port %d", port, s.port)
	}
	if viewerLib != "" {
		lib, err := filepath.Abs(viewerLib)
		if err != nil || lib != s.viewerLib {
			return fmt.Errorf("render viewer %s differs from the server's viewer %s", viewerLib, s.viewerLib)
		}
	}
	return nil
}

func (s *Server) overlaid(rel string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if f, ok := s.overlay[rel]; ok {
		return f.data, true
	}
	return nil, false
}

// addOverlay serves files (paths relative to the document directory)
// instead of the files on disk until the returned release is called. An
// overlay is visible to every render on the server while it is active, so
// concurrent renders may overlay the same path only with the same bytes.
func (s *Server) addOverlay(files map[string][]byte) (func(), error) {
	clean := map[string][]byte{}
	for rel, data := range files {
		key := strings.TrimPrefix(path.Clean("/"+rel), "/")
		if prev, ok := clean[key]; ok && !bytes.Equal(prev, data) {
			return nil, fmt.Errorf("overlay %s is given twice with different content", key)
		}
		clean[key] = data
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, data := range clean {
		if f, ok := s.overlay[key]; ok && !bytes.Equal(f.data, data) {
			return nil, fmt.Errorf("overlay %s is already served with other content by a concurrent render", key)
		}
	}
	for key, data := range clean {
		if f, ok := s.overlay[key]; ok {
			f.refs++
		} else {
			s.overlay[key] = &overlayFile{data: data, refs: 1}
		}
	}
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		for key := range clean {
			if f, ok := s.overlay[key]; ok {
				if f.refs--; f.refs <= 0 {
					delete(s.overlay, key)
				}
			}
		}
	}, nil
}

func serveFile(w http.ResponseWriter, r *http.Request, root, rel string, overlay func(string) ([]byte, bool)) {
	clean := path.Clean("/" + rel)
	if strings.Contains(clean, "..") {
		http.NotFound(w, r)
		return
	}
	if overlay == nil {
		overlay = func(string) ([]byte, bool) { return nil, false }
	}
	if data, ok := overlay(strings.TrimPrefix(clean, "/")); ok {
		if t, ok := contentTypes[strings.ToLower(path.Ext(clean))]; ok {
			w.Header().Set("Content-Type", t)
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		if r.Method != http.MethodHead {
			_, _ = w.Write(data)
		}
		return
	}
	name := filepath.Join(root, filepath.FromSlash(clean))
	if strings.HasSuffix(clean, "/") || clean == "/" {
		name = filepath.Join(name, "index.html")
	}
	f, err := os.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	if t, ok := contentTypes[strings.ToLower(filepath.Ext(name))]; ok {
		w.Header().Set("Content-Type", t)
	}
	// No validators: every render must read the files it serves, never a
	// browser cache entry from another document at the same URL.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(w, f)
}
