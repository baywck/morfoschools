package courses

// Live smoke for the course-builder AI mutation services against a real
// Postgres. Runs only when AISMOKE_DSN is set; scratch rows are deleted after.

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"morfoschools/backend/internal/platform/aiaudit"
)

func TestLiveSmokeCourseBuilderByAI(t *testing.T) {
	dsn := os.Getenv("AISMOKE_DSN")
	if dsn == "" {
		t.Skip("AISMOKE_DSN not set")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	var tenantID, ownerID string
	if err := db.QueryRowContext(ctx, `
		SELECT tenant_id::text, owner_user_id::text FROM courses WHERE owner_user_id IS NOT NULL LIMIT 1`).
		Scan(&tenantID, &ownerID); err != nil {
		t.Skipf("no seeded course owner: %v", err)
	}
	audit := aiaudit.Audit{TenantID: tenantID, ActorID: ownerID, SessionID: "smoke", ToolCallID: "smoke-1", RequestID: "smoke"}

	courseID, err := CreateCourseByAI(ctx, db, AICreateCourseInput{
		TenantID: tenantID, ActorID: ownerID, Title: "SMOKE AI course", Audit: audit,
	})
	if err != nil {
		t.Fatalf("create course: %v", err)
	}
	defer db.ExecContext(ctx, `DELETE FROM courses WHERE id = $1`, courseID)

	if _, err := CreateModulesByAI(ctx, db, tenantID, courseID,
		[]AIModuleCreate{{Title: "Bab 1"}, {Title: "Bab 2"}}, audit); err != nil {
		t.Fatalf("create modules: %v", err)
	}
	detail, err := LoadCourseDetailForAI(ctx, db, tenantID, courseID)
	if err != nil {
		t.Fatalf("load detail: %v", err)
	}
	if len(detail.Modules) != 2 {
		t.Fatalf("expected 2 modules, got %d", len(detail.Modules))
	}
	moduleID := detail.Modules[0].ID

	n, err := CreateLessonsByAI(ctx, db, tenantID, courseID, moduleID, []AILessonCreate{
		{Title: "Pengantar", ContentType: "text", Content: "<p>isi</p>", CompletionMode: "manual"},
		{Title: "Video", ContentType: "video", ContentURL: "https://youtu.be/abc", CompletionMode: "video_end"},
	}, audit)
	if err != nil {
		t.Fatalf("create lessons: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2 lessons, got %d", n)
	}

	detail, _ = LoadCourseDetailForAI(ctx, db, tenantID, courseID)
	lessonID := detail.Modules[0].Lessons[0].ID
	newTitle := "Pengantar (revisi)"
	if err := UpdateLessonByAI(ctx, db, tenantID, courseID, lessonID,
		AILessonPatch{Title: &newTitle}, audit); err != nil {
		t.Fatalf("update lesson: %v", err)
	}

	// Audit rows exist with actor_type='ai_agent'.
	var auditCount int
	if err := db.QueryRowContext(ctx,
		`SELECT count(*) FROM audit_events WHERE resource_id = $1 AND actor_type = 'ai_agent'`, courseID).
		Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount < 2 {
		t.Fatalf("expected >=2 ai_agent audit rows for course, got %d", auditCount)
	}

	// Publishing then attempting an AI mutation must be rejected (non-draft).
	if _, err := db.ExecContext(ctx, `UPDATE courses SET status = 'published' WHERE id = $1`, courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateModulesByAI(ctx, db, tenantID, courseID, []AIModuleCreate{{Title: "Bab 3"}}, audit); !errors.Is(err, ErrCourseNotDraft) {
		t.Fatalf("expected ErrCourseNotDraft on published course, got %v", err)
	}
}
