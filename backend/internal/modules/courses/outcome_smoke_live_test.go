package courses

// Live smoke for the Course→Program outcome connector against a real
// Postgres. Runs only when AISMOKE_DSN is set; creates scratch courses and
// programs and deletes them after.

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestLiveSmokeCourseOutcomeProjection(t *testing.T) {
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
		WHERE s.status = 'active' LIMIT 1`).Scan(&tenantID, &studentID, &ownerID); err != nil {
		t.Skipf("no seeded student+course owner: %v", err)
	}

	makeCourse := func(title string) (courseID, lessonID string) {
		if err := db.QueryRowContext(ctx, `
			INSERT INTO courses (tenant_id, title, status, published_at, owner_user_id)
			VALUES ($1, $2, 'published', now(), $3) RETURNING id`, tenantID, title, ownerID).Scan(&courseID); err != nil {
			t.Fatalf("create course: %v", err)
		}
		var moduleID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO course_modules (tenant_id, course_id, title) VALUES ($1, $2, 'M1') RETURNING id`,
			tenantID, courseID).Scan(&moduleID); err != nil {
			t.Fatalf("create module: %v", err)
		}
		if err := db.QueryRowContext(ctx, `
			INSERT INTO course_lessons (tenant_id, module_id, title) VALUES ($1, $2, 'L1') RETURNING id`,
			tenantID, moduleID).Scan(&lessonID); err != nil {
			t.Fatalf("create lesson: %v", err)
		}
		return courseID, lessonID
	}
	courseA, lessonA := makeCourse("SMOKE outcome A")
	defer db.ExecContext(ctx, `DELETE FROM courses WHERE id = $1`, courseA)
	courseB, lessonB := makeCourse("SMOKE outcome B")
	defer db.ExecContext(ctx, `DELETE FROM courses WHERE id = $1`, courseB)

	var programID, sectionID, itemA, itemB, enrollmentID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO programs (tenant_id, title, status, published_at, created_by, owner_user_id)
		VALUES ($1, 'SMOKE outcome program', 'published', now(), $2, $2) RETURNING id`,
		tenantID, ownerID).Scan(&programID); err != nil {
		t.Fatalf("create program: %v", err)
	}
	defer db.ExecContext(ctx, `DELETE FROM programs WHERE id = $1`, programID)
	if err := db.QueryRowContext(ctx, `
		INSERT INTO program_sections (tenant_id, program_id, title, unlock_mode)
		VALUES ($1, $2, 'S1', 'sequential') RETURNING id`, tenantID, programID).Scan(&sectionID); err != nil {
		t.Fatalf("create section: %v", err)
	}
	addItem := func(courseID string, sort int) (id string) {
		if err := db.QueryRowContext(ctx, `
			INSERT INTO program_items (tenant_id, program_id, section_id, item_type, item_id, sort_order)
			VALUES ($1, $2, $3, 'course', $4, $5) RETURNING id`,
			tenantID, programID, sectionID, courseID, sort).Scan(&id); err != nil {
			t.Fatalf("create item: %v", err)
		}
		return id
	}
	itemA, itemB = addItem(courseA, 0), addItem(courseB, 1)
	if err := db.QueryRowContext(ctx, `
		INSERT INTO program_enrollments (tenant_id, program_id, student_id, status)
		VALUES ($1, $2, $3, 'active') RETURNING id`, tenantID, programID, studentID).Scan(&enrollmentID); err != nil {
		t.Fatalf("create enrollment: %v", err)
	}

	reachable := func(courseID string) bool {
		ok, err := courseReachable(ctx, db, tenantID, studentID, courseID)
		if err != nil {
			t.Fatalf("reachable: %v", err)
		}
		return ok
	}
	if !reachable(courseA) {
		t.Fatal("course A should be reachable in sequential section")
	}
	if reachable(courseB) {
		t.Fatal("course B should be locked until A is completed")
	}

	complete := func(courseID, lessonID string) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := completeLessonAndProject(ctx, tx, tenantID, studentID, courseID, lessonID); err != nil {
			t.Fatalf("complete lesson: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	complete(courseA, lessonA)

	var status, result string
	var completionID sql.NullString
	if err := db.QueryRowContext(ctx, `
		SELECT status, result, course_completion_id::text FROM program_item_progress
		WHERE enrollment_id = $1 AND program_item_id = $2`, enrollmentID, itemA).
		Scan(&status, &result, &completionID); err != nil {
		t.Fatalf("projection for item A missing: %v", err)
	}
	if status != "completed" || result != "passed" || !completionID.Valid {
		t.Fatalf("item A projection wrong: %s/%s valid=%v", status, result, completionID.Valid)
	}
	if err := db.QueryRowContext(ctx, `SELECT status FROM program_enrollments WHERE id = $1`, enrollmentID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "active" {
		t.Fatalf("enrollment should stay active with B incomplete, got %s", status)
	}
	if !reachable(courseB) {
		t.Fatal("course B should unlock after A completes")
	}

	complete(courseB, lessonB)
	if err := db.QueryRowContext(ctx, `SELECT status, result FROM program_enrollments WHERE id = $1`, enrollmentID).Scan(&status, &result); err != nil {
		t.Fatal(err)
	}
	if status != "completed" || result != "passed" {
		t.Fatalf("enrollment should complete/pass after all required items, got %s/%s", status, result)
	}
	if !reachable(courseA) || !reachable(courseB) {
		t.Fatal("completed enrollment should keep courses reviewable")
	}
	var unused string
	if err := db.QueryRowContext(ctx, `
		SELECT status FROM program_item_progress WHERE enrollment_id = $1 AND program_item_id = $2`,
		enrollmentID, itemB).Scan(&unused); err != nil || unused != "completed" {
		t.Fatalf("item B projection wrong: %q %v", unused, err)
	}

	// A later Program containing course A hydrates the existing completion.
	var program2ID, section2ID, enrollment2ID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO programs (tenant_id, title, status, published_at, created_by, owner_user_id)
		VALUES ($1, 'SMOKE outcome program 2', 'published', now(), $2, $2) RETURNING id`,
		tenantID, ownerID).Scan(&program2ID); err != nil {
		t.Fatal(err)
	}
	defer db.ExecContext(ctx, `DELETE FROM programs WHERE id = $1`, program2ID)
	if err := db.QueryRowContext(ctx, `
		INSERT INTO program_sections (tenant_id, program_id, title, unlock_mode)
		VALUES ($1, $2, 'S1', 'always_open') RETURNING id`, tenantID, program2ID).Scan(&section2ID); err != nil {
		t.Fatal(err)
	}
	var item2 string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO program_items (tenant_id, program_id, section_id, item_type, item_id, sort_order)
		VALUES ($1, $2, $3, 'course', $4, 0) RETURNING id`,
		tenantID, program2ID, section2ID, courseA).Scan(&item2); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO program_enrollments (tenant_id, program_id, student_id, status)
		VALUES ($1, $2, $3, 'active') RETURNING id`, tenantID, program2ID, studentID).Scan(&enrollment2ID); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := HydrateCourseCompletions(ctx, tx, tenantID, enrollment2ID); err != nil {
		tx.Rollback()
		t.Fatalf("hydrate: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT status FROM program_item_progress WHERE enrollment_id = $1 AND program_item_id = $2`,
		enrollment2ID, item2).Scan(&status); err != nil || status != "completed" {
		t.Fatalf("hydrated projection wrong: %q %v", status, err)
	}
}

// Access grants are permissions; enrollments materialize lazily per student.
// Verifies: draft programs never leak, publish + first visit materializes,
// sync is idempotent, revocation withdraws sourceless enrollments.
func TestLiveSmokeAccessGateLazyEnrollment(t *testing.T) {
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
		WHERE s.status = 'active' LIMIT 1`).Scan(&tenantID, &studentID, &ownerID); err != nil {
		t.Skipf("no seeded student+course owner: %v", err)
	}

	var courseID, moduleID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO courses (tenant_id, title, status, published_at, owner_user_id)
		VALUES ($1, 'SMOKE gate course', 'published', now(), $2) RETURNING id`, tenantID, ownerID).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	defer db.ExecContext(ctx, `DELETE FROM courses WHERE id = $1`, courseID)
	if err := db.QueryRowContext(ctx, `
		INSERT INTO course_modules (tenant_id, course_id, title) VALUES ($1, $2, 'M1') RETURNING id`,
		tenantID, courseID).Scan(&moduleID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO course_lessons (tenant_id, module_id, title) VALUES ($1, $2, 'L1')`, tenantID, moduleID); err != nil {
		t.Fatal(err)
	}

	// Draft program with a predefined direct-student grant.
	var programID, sectionID, assignmentID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO programs (tenant_id, title, status, created_by, owner_user_id)
		VALUES ($1, 'SMOKE gate program', 'draft', $2, $2) RETURNING id`, tenantID, ownerID).Scan(&programID); err != nil {
		t.Fatal(err)
	}
	defer db.ExecContext(ctx, `DELETE FROM programs WHERE id = $1`, programID)
	if err := db.QueryRowContext(ctx, `
		INSERT INTO program_sections (tenant_id, program_id, title, unlock_mode)
		VALUES ($1, $2, 'S1', 'always_open') RETURNING id`, tenantID, programID).Scan(&sectionID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO program_items (tenant_id, program_id, section_id, item_type, item_id, sort_order)
		VALUES ($1, $2, $3, 'course', $4, 0)`, tenantID, programID, sectionID, courseID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO program_assignments (tenant_id, program_id, target_type, target_id, assigned_by)
		VALUES ($1, $2, 'student', $3, $4) RETURNING id`, tenantID, programID, studentID, ownerID).Scan(&assignmentID); err != nil {
		t.Fatal(err)
	}

	countEnrollments := func() int {
		var n int
		if err := db.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM program_enrollments WHERE program_id = $1 AND student_id = $2`,
			programID, studentID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	sync := func() {
		if err := SyncStudentEnrollments(ctx, db, tenantID, studentID); err != nil {
			t.Fatalf("sync: %v", err)
		}
	}

	// Draft: grant exists but must not materialize or leak.
	sync()
	if countEnrollments() != 0 {
		t.Fatal("draft program grant must not create an enrollment")
	}
	if ok, _ := courseReachable(ctx, db, tenantID, studentID, courseID); ok {
		t.Fatal("draft program must not be reachable")
	}

	// Publish: first student visit materializes exactly one enrollment+source.
	if _, err := db.ExecContext(ctx, `UPDATE programs SET status = 'published', published_at = now() WHERE id = $1`, programID); err != nil {
		t.Fatal(err)
	}
	sync()
	sync() // idempotent steady state
	if countEnrollments() != 1 {
		t.Fatalf("expected exactly one enrollment, got %d", countEnrollments())
	}
	var status, via string
	if err := db.QueryRowContext(ctx, `
		SELECT e.status, e.assigned_via FROM program_enrollments e
		WHERE e.program_id = $1 AND e.student_id = $2`, programID, studentID).Scan(&status, &via); err != nil {
		t.Fatal(err)
	}
	if status != "active" || via != "direct" {
		t.Fatalf("enrollment should be active/direct, got %s/%s", status, via)
	}
	var sources int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM program_enrollment_sources WHERE assignment_id = $1`, assignmentID).Scan(&sources); err != nil {
		t.Fatal(err)
	}
	if sources != 1 {
		t.Fatalf("expected one source row, got %d", sources)
	}
	if ok, _ := courseReachable(ctx, db, tenantID, studentID, courseID); !ok {
		t.Fatal("published program with grant must be reachable")
	}

	// Revoke: end grant, drop sources — next visit withdraws the enrollment.
	if _, err := db.ExecContext(ctx, `UPDATE program_assignments SET status = 'ended', ends_at = now() WHERE id = $1`, assignmentID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM program_enrollment_sources WHERE assignment_id = $1`, assignmentID); err != nil {
		t.Fatal(err)
	}
	sync()
	if err := db.QueryRowContext(ctx, `
		SELECT e.status FROM program_enrollments e
		WHERE e.program_id = $1 AND e.student_id = $2`, programID, studentID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "withdrawn" {
		t.Fatalf("sourceless enrollment should be withdrawn, got %s", status)
	}
	if ok, _ := courseReachable(ctx, db, tenantID, studentID, courseID); ok {
		t.Fatal("revoked access must not stay reachable")
	}

	// All-students grant on the same program revives the enrollment lazily.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO program_assignments (tenant_id, program_id, target_type, assigned_by)
		VALUES ($1, $2, 'all_students', $3)`, tenantID, programID, ownerID); err != nil {
		t.Fatal(err)
	}
	sync()
	if err := db.QueryRowContext(ctx, `
		SELECT e.status FROM program_enrollments e
		WHERE e.program_id = $1 AND e.student_id = $2`, programID, studentID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "active" {
		t.Fatalf("all_students grant should revive enrollment, got %s", status)
	}

	// Scheduled windows: a closed window revokes lazily on the next visit;
	// a future window stays dormant until its hour arrives.
	if _, err := db.ExecContext(ctx, `
		UPDATE program_assignments SET ends_at = now()
		WHERE tenant_id = $1 AND program_id = $2 AND target_type = 'all_students'`, tenantID, programID); err != nil {
		t.Fatal(err)
	}
	sync()
	if err := db.QueryRowContext(ctx, `
		SELECT e.status FROM program_enrollments e
		WHERE e.program_id = $1 AND e.student_id = $2`, programID, studentID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "withdrawn" {
		t.Fatalf("expired grant window should withdraw enrollment, got %s", status)
	}

	var schedID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO program_assignments (tenant_id, program_id, target_type, target_id, assigned_by, starts_at)
		VALUES ($1, $2, 'student', $3, $4, now() + interval '1 hour') RETURNING id`,
		tenantID, programID, studentID, ownerID).Scan(&schedID); err != nil {
		t.Fatal(err)
	}
	sync()
	if err := db.QueryRowContext(ctx, `
		SELECT e.status FROM program_enrollments e
		WHERE e.program_id = $1 AND e.student_id = $2`, programID, studentID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "withdrawn" {
		t.Fatalf("future-scheduled grant must stay dormant, got %s", status)
	}
	if _, err := db.ExecContext(ctx, `UPDATE program_assignments SET starts_at = now() - interval '1 minute' WHERE id = $1`, schedID); err != nil {
		t.Fatal(err)
	}
	sync()
	if err := db.QueryRowContext(ctx, `
		SELECT e.status FROM program_enrollments e
		WHERE e.program_id = $1 AND e.student_id = $2`, programID, studentID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "active" {
		t.Fatalf("grant window opening should activate enrollment on next visit, got %s", status)
	}
}
