package driver

import (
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

// server serves one document directory and the viewer's lib directory.
type server struct {
	srv *http.Server
	ln  net.Listener
}

func serveFile(w http.ResponseWriter, r *http.Request, root, rel string, overlay map[string][]byte) {
	clean := path.Clean("/" + rel)
	if strings.Contains(clean, "..") {
		http.NotFound(w, r)
		return
	}
	if data, ok := overlay[strings.TrimPrefix(clean, "/")]; ok {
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

// startServer listens on localhost:port.
func startServer(port int, documentDir, viewerLib string, overlay map[string][]byte) (*server, error) {
	mux := http.NewServeMux()
	mux.HandleFunc(DocumentBase+"/", func(w http.ResponseWriter, r *http.Request) {
		serveFile(w, r, documentDir, strings.TrimPrefix(r.URL.Path, DocumentBase), overlay)
	})
	mux.HandleFunc(ViewerBase+"/", func(w http.ResponseWriter, r *http.Request) {
		serveFile(w, r, viewerLib, strings.TrimPrefix(r.URL.Path, ViewerBase), nil)
	})
	ln, err := net.Listen("tcp", fmt.Sprintf("localhost:%d", port))
	if err != nil {
		return nil, err
	}
	s := &server{srv: &http.Server{Handler: mux, ReadHeaderTimeout: 30 * time.Second}, ln: ln}
	go func() { _ = s.srv.Serve(ln) }()
	return s, nil
}

func (s *server) close() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = s.srv.Shutdown(ctx)
}
