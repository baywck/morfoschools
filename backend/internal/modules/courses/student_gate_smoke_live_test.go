package courses

// Live smoke for the split student gate: a sequentially-locked course must be
// LISTED (flagged, with the prerequisite named) yet still be UNREACHABLE.
//
// This one test fails if either half regresses — hiding locked items again, or
// letting a locked item be opened. Runs only when AISMOKE_DSN is set; creates
// scratch rows and deletes them after.

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestLiveSmokeLockedCourseIsListedButNotReachable(t *testing.T) {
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

	var tenantID, studentID, ownerID string
	if err := db.QueryRowContext(ctx, `
		SELECT s.tenant_id::text, s.id::text, c.owner_user_id::text
		FROM students s
		JOIN courses c ON c.tenant_id = s.tenant_id
		WHERE s.status = 'active' AND c.owner_user_id IS NOT NULL LIMIT 1`).
		Scan(&tenantID, &studentID, &ownerID); err != nil {
		t.Skipf("no seeded student+course owner: %v", err)
	}

	makeCourse := func(title string) (courseID string) {
		if err := db.QueryRowContext(ctx, `
			INSERT INTO courses (tenant_id, title, status, published_at, owner_user_id)
			VALUES ($1, $2, 'published', now(), $3) RETURNING id`,
			tenantID, title, ownerID).Scan(&courseID); err != nil {
			t.Fatalf("create course: %v", err)
		}
		return courseID
	}
	const titleA = "SMOKE gate A"
	courseA := makeCourse(titleA)
	defer db.ExecContext(ctx, `DELETE FROM courses WHERE id = $1`, courseA)
	courseB := makeCourse("SMOKE gate B")
	defer db.ExecContext(ctx, `DELETE FROM courses WHERE id = $1`, courseB)

	var programID, sectionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO programs (tenant_id, title, status, published_at, created_by, owner_user_id)
		VALUES ($1, 'SMOKE gate program', 'published', now(), $2, $2) RETURNING id`,
		tenantID, ownerID).Scan(&programID); err != nil {
		t.Fatalf("create program: %v", err)
	}
	defer db.ExecContext(ctx, `DELETE FROM programs WHERE id = $1`, programID)
	if err := db.QueryRowContext(ctx, `
		INSERT INTO program_sections (tenant_id, program_id, title, unlock_mode)
		VALUES ($1, $2, 'S1', 'sequential') RETURNING id`,
		tenantID, programID).Scan(&sectionID); err != nil {
		t.Fatalf("create section: %v", err)
	}
	addItem := func(courseID string, sort int) {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO program_items (tenant_id, program_id, section_id, item_type, item_id, sort_order, is_required)
			VALUES ($1, $2, $3, 'course', $4, $5, true)`,
			tenantID, programID, sectionID, courseID, sort); err != nil {
			t.Fatalf("create item: %v", err)
		}
	}
	addItem(courseA, 0)
	addItem(courseB, 1)
	if _, err := db.ExecContext(ctx, `
		INSERT INTO program_enrollments (tenant_id, program_id, student_id, status)
		VALUES ($1, $2, $3, 'active')`, tenantID, programID, studentID); err != nil {
		t.Fatalf("create enrollment: %v", err)
	}

	rows, err := listMyCourses(ctx, db, tenantID, studentID)
	if err != nil {
		t.Fatalf("listMyCourses: %v", err)
	}
	byID := map[string]MyCourseRow{}
	for _, r := range rows {
		byID[r.ID] = r
	}

	a, ok := byID[courseA]
	if !ok {
		t.Fatal("course A missing from list")
	}
	if !a.Unlocked || a.BlockedBy != nil {
		t.Fatalf("course A should be unlocked with no blocker, got unlocked=%v blockedBy=%v", a.Unlocked, a.BlockedBy)
	}

	// The point of the change: B is present, not filtered away.
	b, ok := byID[courseB]
	if !ok {
		t.Fatal("locked course B must still be listed, not hidden")
	}
	if b.Unlocked {
		t.Fatal("course B should be locked until A is completed")
	}
	if b.BlockedBy == nil || *b.BlockedBy != titleA {
		t.Fatalf("course B should name %q as the blocker, got %v", titleA, b.BlockedBy)
	}

	// The other half: listed must not mean openable.
	reachable, err := courseReachable(ctx, db, tenantID, studentID, courseB)
	if err != nil {
		t.Fatalf("courseReachable: %v", err)
	}
	if reachable {
		t.Fatal("locked course B must stay unreachable — visible is not openable")
	}
}
