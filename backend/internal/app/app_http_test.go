package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestApp() *App {
	a, _ := New(Config{Port: "8080", AppEnv: "test"}, nil, nil)
	return a
}

func TestHealthz(t *testing.T) {
	a := newTestApp()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()

	a.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected application/json, got %s", ct)
	}
}

func TestReadyz(t *testing.T) {
	a := newTestApp()
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	w := httptest.NewRecorder()

	a.Handler().ServeHTTP(w, req)

	// Without DB, readyz still returns 200 (db shows as not_configured)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestSecurityHeaders(t *testing.T) {
	a := newTestApp()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()

	a.Handler().ServeHTTP(w, req)

	headers := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "strict-origin-when-cross-origin",
	}
	for key, expected := range headers {
		if got := w.Header().Get(key); got != expected {
			t.Errorf("header %s: expected %q, got %q", key, expected, got)
		}
	}
}

func TestProductionCORSRequiresConfiguredOrigin(t *testing.T) {
	a, _ := New(Config{Port: "8080", AppEnv: "production"}, nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Origin", "http://localhost:1666")
	w := httptest.NewRecorder()

	a.Handler().ServeHTTP(w, req)

	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected production to reject unconfigured dev origin, got %q", got)
	}
}

func TestProductionCORSAllowsConfiguredOrigin(t *testing.T) {
	a, _ := New(Config{Port: "8080", AppEnv: "production", CORSAllowedOrigins: "https://app.example.com, https://admin.example.com"}, nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Origin", "https://admin.example.com")
	w := httptest.NewRecorder()

	a.Handler().ServeHTTP(w, req)

	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "https://admin.example.com" {
		t.Fatalf("expected configured production origin, got %q", got)
	}
}

func TestCORSPreflight(t *testing.T) {
	for _, origin := range []string{
		"http://localhost:1666",
		"http://localhost:3000",
		"http://localhost:3001",
		"http://127.0.0.1:1666",
		"http://192.168.1.25:1666",
		"http://100.64.10.20:1666",
	} {
		a := newTestApp()
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/anything", nil)
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()

		a.Handler().ServeHTTP(w, req)

		if w.Code != http.StatusNoContent {
			t.Errorf("%s: expected 204, got %d", origin, w.Code)
		}
		if got := w.Header().Get("Access-Control-Allow-Origin"); got != origin {
			t.Errorf("%s: expected allowed origin, got %q", origin, got)
		}
	}
}

func TestCORSRejectsUnknownOrigin(t *testing.T) {
	for _, origin := range []string{
		"http://evil.com",
		"https://100.64.10.20:1666",
		"http://100.64.10.20:9999",
		"http://example.test:1666",
	} {
		a := newTestApp()
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()

		a.Handler().ServeHTTP(w, req)

		if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("%s: expected no CORS header for unknown origin, got %q", origin, got)
		}
	}
}

func TestCSRFMiddlewareRejectsUnsafeRequestWithoutCookie(t *testing.T) {
	a := newTestApp()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.Header.Set("X-CSRF-Token", "header-only-token")
	w := httptest.NewRecorder()

	a.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
}

func TestRequestIDGenerated(t *testing.T) {
	a := newTestApp()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()

	a.Handler().ServeHTTP(w, req)

	if got := w.Header().Get("X-Request-ID"); got == "" {
		t.Error("expected X-Request-ID header to be set")
	}
}

func TestRequestIDPreserved(t *testing.T) {
	a := newTestApp()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("X-Request-ID", "custom-123")
	w := httptest.NewRecorder()

	a.Handler().ServeHTTP(w, req)

	if got := w.Header().Get("X-Request-ID"); got != "custom-123" {
		t.Errorf("expected custom-123, got %q", got)
	}
}
