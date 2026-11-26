package app

import (
	"context"
	"errors"
	"fmt"
	"testing"

	identitymodule "morfoschools/backend/internal/modules/identity"
	"morfoschools/backend/internal/platform/ai"
)

func TestDeriveAIScopeKey(t *testing.T) {
	cases := []struct {
		name   string
		active map[string]string
		want   string
	}{
		{"nil is global", nil, "global"},
		{"empty is global", map[string]string{}, "global"},
		{"unrelated keys are global", map[string]string{"userId": "u1"}, "global"},
		{"examId scopes to exam", map[string]string{"examId": "e1"}, "exam:e1"},
		{"examID alias", map[string]string{"examID": "e2"}, "exam:e2"},
		{"exam_id alias", map[string]string{"exam_id": "e3"}, "exam:e3"},
		{"blank examId falls back to global", map[string]string{"examId": "   "}, "global"},
		{"courseId scopes to course", map[string]string{"courseId": "c1"}, "course:c1"},
		{"programId scopes to program", map[string]string{"programId": "p1"}, "program:p1"},
		{"examId wins over courseId", map[string]string{"examId": "e1", "courseId": "c1"}, "exam:e1"},
		{"courseId wins over programId", map[string]string{"courseId": "c1", "programId": "p1"}, "course:c1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := deriveAIScopeKey("", tc.active); got != tc.want {
				t.Fatalf("deriveAIScopeKey(%v) = %q, want %q", tc.active, got, tc.want)
			}
		})
	}
	if got := deriveAIScopeKey("magic", map[string]string{"examId": "e1"}); got != "magic:exam:e1" {
		t.Fatalf("magic route scope = %q, want magic:exam:e1", got)
	}
}

func TestCompactAIActorContextIncludesIdentityAndTeacherSubjects(t *testing.T) {
	actor := identitymodule.ActorContext{
		DisplayName: "Guru Demo",
		Email:       "guru@example.com",
		Roles:       []string{"teacher"},
		Tenant:      &identitymodule.ActorTenantContext{Name: "SMA 1", Code: "SMA1"},
		Teacher: &identitymodule.ActorTeacherContext{
			Specialization: "Matematika",
			Subjects: []identitymodule.ActorSubjectContext{
				{Name: "Matematika"},
				{Code: "FIS"},
			},
		},
	}

	out := compactAIActorContext(actor)

	if out.DisplayName != "Guru Demo" || out.Email != "guru@example.com" {
		t.Fatalf("identity not carried through: %#v", out)
	}
	if len(out.Roles) != 1 || out.Roles[0] != "teacher" {
		t.Fatalf("roles not carried through: %#v", out.Roles)
	}
	if out.Tenant["name"] != "SMA 1" || out.Tenant["code"] != "SMA1" {
		t.Fatalf("tenant not carried through: %#v", out.Tenant)
	}
	subjects, ok := out.Teacher["subjects"].([]string)
	if !ok || len(subjects) != 2 || subjects[0] != "Matematika" || subjects[1] != "FIS" {
		t.Fatalf("teacher subjects not compacted (name/code fallback): %#v", out.Teacher["subjects"])
	}
	if out.Teacher["specialization"] != "Matematika" {
		t.Fatalf("specialization not carried through: %#v", out.Teacher)
	}
}

func TestCompactAIActorContextCapsSubjectsAtEight(t *testing.T) {
	subjects := make([]identitymodule.ActorSubjectContext, 0, 12)
	for i := 0; i < 12; i++ {
		subjects = append(subjects, identitymodule.ActorSubjectContext{Name: fmt.Sprintf("S%d", i)})
	}
	out := compactAIActorContext(identitymodule.ActorContext{
		Teacher: &identitymodule.ActorTeacherContext{Subjects: subjects},
	})
	got := out.Teacher["subjects"].([]string)
	if len(got) != 8 {
		t.Fatalf("expected subjects capped at 8, got %d", len(got))
	}
}

func TestShouldRetryStreamError(t *testing.T) {
	empty := fmt.Errorf("wrap: %w", ai.ErrEmptyProviderResponse)
	gatewayError := fmt.Errorf("wrap: %w", &ai.ProviderStatusError{StatusCode: 500})
	rateLimited := &ai.ProviderStatusError{StatusCode: 429}
	badRequest := &ai.ProviderStatusError{StatusCode: 400}

	cases := []struct {
		name      string
		err       error
		forwarded bool
		ctxErr    error
		want      bool
	}{
		{"empty and nothing forwarded retries", empty, false, nil, true},
		{"empty but already forwarded does not retry", empty, true, nil, false},
		{"empty but context canceled does not retry", empty, false, context.Canceled, false},
		{"wrapped 500 gateway error retries", gatewayError, false, nil, true},
		{"429 rate limited retries", rateLimited, false, nil, true},
		{"400 bad request does not retry", badRequest, false, nil, false},
		{"400 already forwarded does not retry", badRequest, true, nil, false},
		{"other error does not retry", errors.New("boom"), false, nil, false},
		{"nil error does not retry", nil, false, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldRetryStreamError(tc.err, tc.forwarded, tc.ctxErr); got != tc.want {
				t.Fatalf("shouldRetryStreamError(%v, forwarded=%v, ctxErr=%v) = %v, want %v", tc.err, tc.forwarded, tc.ctxErr, got, tc.want)
			}
		})
	}
}

func TestAIChatLimiterAllowsNormalPaceBlocksBurst(t *testing.T) {
	l := newAIChatLimiter()
	for i := 0; i < aiChatTurnsPerMinute; i++ {
		if !l.allow("guru-1") {
			t.Fatalf("turn %d within budget must be allowed", i+1)
		}
	}
	if l.allow("guru-1") {
		t.Fatal("turn beyond the per-minute budget must be blocked")
	}
	// Another user is unaffected.
	if !l.allow("guru-2") {
		t.Fatal("limiter must be per-user")
	}
}
