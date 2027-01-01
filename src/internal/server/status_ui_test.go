package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agy-byom/internal/config"
	"agy-byom/internal/telemetry"
	"agy-byom/internal/version"
)

func newStatusTestServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	store, err := config.NewStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	tel := telemetry.NewStore(dir)
	return New(store, tel)
}

func TestStatusUIServesCompactFormHTML(t *testing.T) {
	srv := newStatusTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	req.Host = "127.0.0.1:24180"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /status = %d, want 200", rec.Code)
	}
	ct := rec.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/html") {
		t.Fatalf("Content-Type = %q, want text/html", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{"AntiLocal Status", "/healthz", "/api/v1/overview", "/api/v1/reload", "/api/v1/shutdown", "Reload Config", "Stop AntiLocal"} {
		if !strings.Contains(body, want) {
			t.Fatalf("/status HTML missing expected token %q", want)
		}
	}
}

func TestHealthzIncludesVersionAndPID(t *testing.T) {
	srv := newStatusTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz = %d, want 200", rec.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode /healthz: %v", err)
	}
	if payload["ok"] != true {
		t.Fatalf("ok = %v, want true", payload["ok"])
	}
	if payload["version"] != version.Version {
		t.Fatalf("version = %v, want %s", payload["version"], version.Version)
	}
	if pid, ok := payload["pid"].(float64); !ok || pid <= 0 {
		t.Fatalf("pid = %v, want > 0", payload["pid"])
	}
}

func TestShutdownEndpointInvokesShutdownFunc(t *testing.T) {
	srv := newStatusTestServer(t)
	called := make(chan struct{}, 1)
	var count atomic.Int32
	srv.SetShutdownFunc(func() {
		count.Add(1)
		select {
		case called <- struct{}{}:
		default:
		}
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/shutdown", strings.NewReader("{}"))
	req.Host = "127.0.0.1:24180"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/shutdown = %d, want 200", rec.Code)
	}
	select {
	case <-called:
	case <-time.After(1 * time.Second):
		t.Fatal("shutdown callback was not invoked")
	}
	if count.Load() != 1 {
		t.Fatalf("shutdown callback count = %d, want 1", count.Load())
	}
}
