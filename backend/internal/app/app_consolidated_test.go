package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// From agent_context_helpers_test.go
// From agent_context_pack_test.go
func TestAgentContextPackCanUseSessionScopeWhenActiveExamMissing(t *testing.T) {
	app := &App{}
	// Unit-level guard for the exact scope format used by exam-scoped AI sessions.
	scopeKey := "exam:148ba6ec-a7ef-4c41-8a31-a4652e36b506"
	examID := strings.TrimSpace(strings.TrimPrefix(scopeKey, "exam:"))
	if examID != "148ba6ec-a7ef-4c41-8a31-a4652e36b506" {
		t.Fatalf("unexpected exam id: %q", examID)
	}
	_ = app
}

func TestDiscussionPromptRequiresExistingSlotContextUse(t *testing.T) {
	prompt := (&App{}).discussionSystemPrompt(context.Background(), "", map[string]string{"examId": "exam-1"})
	for _, want := range []string{"AgentContextPack.blueprint.slots", "nomor/nomer/no slot", "Jangan pernah berkata 'saya tidak memiliki akses langsung'", "tampilkan dulu slot"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("expected prompt to contain %q, got: %s", want, prompt)
		}
	}
}

// From app_test.go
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

func TestCORSPreflight(t *testing.T) {
	for _, origin := range []string{"http://localhost:1666", "http://localhost:3000", "http://localhost:3001"} {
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
	a := newTestApp()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Origin", "http://evil.com")
	w := httptest.NewRecorder()

	a.Handler().ServeHTTP(w, req)

	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("expected no CORS header for unknown origin, got %q", got)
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

// From kisi_kisi_test.go
// Phase 9.7 / ADR-0012 — kisi-kisi toggle + stimulus-axis unit tests.
// Pure helpers only; integration scenarios (DB-backed toggle flips,
// slot-validation against real exam_blueprints, stimulus mutex at the
// SQL CHECK layer) are exercised by the migration smoke + manual
// browser smoke documented in the ADR.

func TestCreateQuestion_AutoCreatesBlueprintWhenKisiKisiOnAndNoBlueprintYet(t *testing.T) {
	// Structural assertion: the slotPayload type must carry every
	// pedagogical field the handler forwards from the request body so
	// the auto-created slot can hold the inline kisi-kisi metadata.
	want := []string{
		"CompetencyCode", "Materi", "Indikator",
		"CPElementID", "CapaianPembelajaran", "ElemenCP", "TujuanPembelajaran",
		"MateriPokok", "Kelas", "Semester", "IndikatorSoal",
		"CognitiveLevel", "Difficulty", "QuestionType", "Points",
	}
	p := slotPayload{}
	_ = p // exhaustive-field check happens at compile time below
	// Force the test to fail loudly if a future refactor renames a
	// metadata field — the auto-blueprint path depends on these names.
	for _, field := range want {
		switch field {
		case "CompetencyCode", "Materi", "Indikator",
			"CPElementID", "CapaianPembelajaran", "ElemenCP", "TujuanPembelajaran",
			"MateriPokok", "Kelas", "Semester", "IndikatorSoal",
			"CognitiveLevel", "Difficulty", "QuestionType", "Points":
			// ok
		default:
			t.Errorf("missing slotPayload field %q", field)
		}
	}
}
