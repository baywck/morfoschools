package programs

// Live smoke for the program-builder AI mutation services against a real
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

func TestLiveSmokeProgramBuilderByAI(t *testing.T) {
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

	// Need a tenant and an actor who owns a published course to reference.
	var tenantID, ownerID, courseID string
	if err := db.QueryRowContext(ctx, `
		SELECT tenant_id::text, owner_user_id::text, id::text
		FROM courses WHERE owner_user_id IS NOT NULL AND status = 'published' LIMIT 1`).
		Scan(&tenantID, &ownerID, &courseID); err != nil {
		t.Skipf("no seeded published course owner: %v", err)
	}
	audit := aiaudit.Audit{TenantID: tenantID, ActorID: ownerID, SessionID: "smoke", ToolCallID: "smoke-1", RequestID: "smoke"}

	programID, err := CreateProgramByAI(ctx, db, AICreateProgramInput{
		TenantID: tenantID, ActorID: ownerID, Title: "SMOKE AI program", Kind: "regular", Audit: audit,
	})
	if err != nil {
		t.Fatalf("create program: %v", err)
	}
	defer db.ExecContext(ctx, `DELETE FROM programs WHERE id = $1`, programID)

	if _, err := CreateSectionsByAI(ctx, db, tenantID, ownerID, programID,
		[]AISectionCreate{{Title: "Tahap 1", UnlockMode: "sequential"}}, audit); err != nil {
		t.Fatalf("create sections: %v", err)
	}
	sections, err := NewProgramRepository(db).ListSections(ctx, tenantID, programID)
	if err != nil {
		t.Fatalf("list sections: %v", err)
	}
	if len(sections) != 1 {
		t.Fatalf("expected 1 section, got %d", len(sections))
	}
	sectionID := sections[0].ID

	// Add a valid course item.
	if _, err := AddItemsByAI(ctx, db, tenantID, ownerID, programID,
		[]AIItemCreate{{SectionID: sectionID, ItemType: "course", ItemID: courseID, IsRequired: true}}, audit); err != nil {
		t.Fatalf("add item: %v", err)
	}

	// Duplicate item must be rejected.
	if _, err := AddItemsByAI(ctx, db, tenantID, ownerID, programID,
		[]AIItemCreate{{SectionID: sectionID, ItemType: "course", ItemID: courseID, IsRequired: true}}, audit); !errors.Is(err, ErrItemInvalid) {
		t.Fatalf("expected ErrItemInvalid on duplicate, got %v", err)
	}

	// Archived reference must be rejected.
	var archivedID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO courses (tenant_id, title, status, owner_user_id)
		VALUES ($1, 'SMOKE archived ref', 'archived', $2) RETURNING id`, tenantID, ownerID).Scan(&archivedID); err != nil {
		t.Fatal(err)
	}
	defer db.ExecContext(ctx, `DELETE FROM courses WHERE id = $1`, archivedID)
	if _, err := AddItemsByAI(ctx, db, tenantID, ownerID, programID,
		[]AIItemCreate{{SectionID: sectionID, ItemType: "course", ItemID: archivedID, IsRequired: true}}, audit); !errors.Is(err, ErrItemInvalid) {
		t.Fatalf("expected ErrItemInvalid on archived ref, got %v", err)
	}

	// Non-owner must be rejected.
	if _, err := CreateSectionsByAI(ctx, db, tenantID, "00000000-0000-0000-0000-000000000000", programID,
		[]AISectionCreate{{Title: "X", UnlockMode: "always_open"}}, audit); !errors.Is(err, ErrProgramNotOwned) {
		t.Fatalf("expected ErrProgramNotOwned for foreign actor, got %v", err)
	}

	// Published program locks structure.
	if _, err := db.ExecContext(ctx, `UPDATE programs SET status = 'published' WHERE id = $1`, programID); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateSectionsByAI(ctx, db, tenantID, ownerID, programID,
		[]AISectionCreate{{Title: "Tahap 2", UnlockMode: "sequential"}}, audit); !errors.Is(err, ErrProgramNotDraft) {
		t.Fatalf("expected ErrProgramNotDraft on published program, got %v", err)
	}

	var auditCount int
	if err := db.QueryRowContext(ctx,
		`SELECT count(*) FROM audit_events WHERE resource_id = $1 AND actor_type = 'ai_agent'`, programID).
		Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount < 3 {
		t.Fatalf("expected >=3 ai_agent audit rows for program, got %d", auditCount)
	}
}
