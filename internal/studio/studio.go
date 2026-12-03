// Package studio provides the local, read-only browser workbench.
package studio

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/service"
)

//go:embed web/index.html web/studio.css web/studio.js
var assets embed.FS

// Handler exposes embedded assets and explicitly bound shared dispatchers.
type Handler struct {
	host   string
	token  string
	query  func(context.Context, service.QueryRequest) (service.QueryResult, error)
	active chan struct{}
	jobs   *jobEndpoint
}

func New(host string, inspection *service.Inspection) (*Handler, error) {
	if inspection == nil {
		return nil, errors.New("inspection binding required")
	}
	ip, port, err := net.SplitHostPort(host)
	if err != nil || ip != "127.0.0.1" || port == "" || port == "0" {
		return nil, errors.New("explicit IPv4 loopback endpoint required")
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return nil, err
	}
	return &Handler{host: host, token: hex.EncodeToString(secret[:]), query: inspection.Query, active: make(chan struct{}, 1)}, nil
}

// LaunchURL is a private, one-launch URL. Its fragment is never sent in HTTP
// requests; browser code removes it immediately and keeps the token in memory.
func (h *Handler) LaunchURL() string {
	return "http://" + h.host + "/#" + h.token
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; object-src 'none'")
	if r.Host != h.host || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+h.host) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if r.URL.RawQuery != "" || r.URL.RawPath != "" || r.URL.ForceQuery {
		http.NotFound(w, r)
		return
	}
	switch r.URL.Path {
	case "/api/query":
		h.serveQuery(w, r)
	case "/api/jobs":
		if h.jobs == nil {
			http.NotFound(w, r)
			return
		}
		h.jobs.serve(w, r, h.host)
	case "/", "/studio.css", "/studio.js":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name, contentType := "index.html", "text/html; charset=utf-8"
		switch r.URL.Path {
		case "/studio.css":
			name, contentType = "studio.css", "text/css; charset=utf-8"
		case "/studio.js":
			name, contentType = "studio.js", "text/javascript; charset=utf-8"
		}
		data, err := assets.ReadFile("web/" + name)
		if err != nil {
			http.Error(w, "Unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(data)
	default:
		http.NotFound(w, r)
	}
}

func (h *Handler) serveQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.Header.Get("Origin") != "http://"+h.host || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+h.token)) != 1 {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if !strings.EqualFold(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "Unsupported media type", http.StatusUnsupportedMediaType)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, service.MaxQueryRequestBytes)
	defer r.Body.Close()
	select {
	case h.active <- struct{}{}:
		defer func() { <-h.active }()
	default:
		writeError(w, http.StatusTooManyRequests, service.ErrResponseLimit)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var oversized *http.MaxBytesError
		if errors.As(err, &oversized) {
			writeError(w, http.StatusRequestEntityTooLarge, service.ErrRequestLimit)
		} else {
			writeError(w, http.StatusBadRequest, service.ErrInvalidPage)
		}
		return
	}
	req, err := service.DecodeQueryRequest(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := h.query(ctx, req)
	if err != nil {
		status := http.StatusInternalServerError
		switch service.ErrorCode(err) {
		case service.InvalidInput:
			status = http.StatusBadRequest
		case service.Denied:
			status = http.StatusForbidden
		case service.Stale:
			status = http.StatusConflict
		case service.Unavailable:
			status = http.StatusNotFound
		case service.Canceled:
			status = http.StatusRequestTimeout
		case service.ResourceLimit:
			status = http.StatusRequestEntityTooLarge
		}
		writeError(w, status, err)
		return
	}
	b, err := json.Marshal(result)
	if err != nil || len(b) > service.MaxQueryResponseBytes {
		writeError(w, http.StatusRequestEntityTooLarge, service.ErrResponseLimit)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

func writeError(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(service.DescribeError(err))
}
