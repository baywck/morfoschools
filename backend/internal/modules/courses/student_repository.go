package courses

import (
	"context"
	"database/sql"

	programsmodule "morfoschools/backend/internal/modules/programs"
)

// ponytail: this file queries programs tables (enrollments/items) from the
// courses module — same DB, same SQL-in-repo pattern. StudentIDForUser and
// SyncStudentEnrollments are exported because the exams module needs the exact
// same student resolution and lazy enrollment materialization (including the
// course-completion hydration, which must run whichever student page is
// visited first). Extract internal/modules/enrollment if a third module wants
// them, or the moment courses itself needs to import exams.

// StudentIDForUser resolves the caller's student profile; empty when the
// user is not a student in this tenant.
func StudentIDForUser(ctx context.Context, db *sql.DB, tenantID, userID string) (string, error) {
	var id string
	err := db.QueryRowContext(ctx,
		`SELECT id FROM students WHERE tenant_id = $1 AND user_id = $2 AND status = 'active'`,
		tenantID, userID,
	).Scan(&id)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return id, err
}

// assignmentMatchesStudent is the ONE definition of "this access grant
// covers this student right now" — shared by the fast path and the
// materializing sync so they can never disagree. Expects aliases a
// (program_assignments) and s (students). Grants can be scheduled: a future
// starts_at keeps the grant dormant until its time arrives (lazy sync means
// no cron is needed — the next student visit after the hour opens it).
const assignmentMatchesStudent = `a.status = 'active'
	AND (a.starts_at IS NULL OR a.starts_at <= now())
	AND (a.ends_at IS NULL OR a.ends_at > now())
	AND (a.target_type = 'all_students'
		OR (a.target_type = 'class_section' AND a.target_id = s.class_section_id)
		OR (a.target_type = 'student' AND a.target_id = s.id))`

// sourceIsStale marks materialized sources whose grant no longer applies:
// grant ended/expired, or a class grant that no longer matches the student's
// class. Expects aliases pa (program_assignments) and st (students).
const sourceIsStale = `(pa.status <> 'active'
	OR (pa.ends_at IS NOT NULL AND pa.ends_at <= now())
	OR (pa.target_type = 'class_section' AND pa.target_id IS DISTINCT FROM st.class_section_id))`

// SyncStudentEnrollments materializes enrollments for this student from any
// active access grant covering them (direct, class, or all-students).
// Grants are the permission; enrollment rows are created lazily here, one
// student per visit, so opening a program to thousands of students never
// bulk-writes. Idempotent; steady state is a single read.
func SyncStudentEnrollments(ctx context.Context, db *sql.DB, tenantID, studentID string) error {
	// Fast path: skip the write transaction entirely unless there is a grant
	// to materialize, a stale class source, or a sourceless active enrollment.
	var needsSync bool
	if err := db.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM program_assignments a
			JOIN programs p ON p.id = a.program_id AND p.status = 'published'
			JOIN students s ON s.tenant_id = a.tenant_id AND s.id = $2
			WHERE a.tenant_id = $1 AND `+assignmentMatchesStudent+`
			  AND NOT EXISTS (
				SELECT 1 FROM program_enrollment_sources src
				JOIN program_enrollments e ON e.id = src.enrollment_id
				WHERE src.assignment_id = a.id AND e.student_id = s.id))
		OR EXISTS(
			SELECT 1 FROM program_enrollment_sources src
			JOIN program_assignments pa ON pa.id = src.assignment_id
			JOIN program_enrollments e ON e.id = src.enrollment_id
			JOIN students st ON st.id = e.student_id
			WHERE e.tenant_id = $1 AND e.student_id = $2 AND `+sourceIsStale+`)
		OR EXISTS(
			SELECT 1 FROM program_enrollments e
			WHERE e.tenant_id = $1 AND e.student_id = $2 AND e.status = 'active'
			  AND NOT EXISTS (SELECT 1 FROM program_enrollment_sources s2 WHERE s2.enrollment_id = e.id))`,
		tenantID, studentID).Scan(&needsSync); err != nil {
		return err
	}
	if !needsSync {
		return nil
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `
		SELECT a.id, a.program_id,
		       CASE a.target_type WHEN 'class_section' THEN 'class_assignment' WHEN 'student' THEN 'direct' ELSE 'admin' END
		FROM program_assignments a
		JOIN programs p ON p.id = a.program_id AND p.status = 'published'
		JOIN students s ON s.tenant_id = a.tenant_id AND s.id = $2
		WHERE a.tenant_id = $1 AND `+assignmentMatchesStudent,
		tenantID, studentID)
	if err != nil {
		return err
	}
	type source struct{ assignmentID, programID, via string }
	var sources []source
	for rows.Next() {
		var s source
		if err := rows.Scan(&s.assignmentID, &s.programID, &s.via); err != nil {
			rows.Close()
			return err
		}
		sources = append(sources, s)
	}
	rows.Close()
	for _, s := range sources {
		var enrollmentID string
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO program_enrollments (tenant_id, program_id, student_id, assignment_id, assigned_via, status)
			VALUES ($1, $2, $3, $4, $5, 'active')
			ON CONFLICT (tenant_id, program_id, student_id) DO UPDATE
			SET status = CASE WHEN program_enrollments.status IN ('draft','suspended','withdrawn') THEN 'active' ELSE program_enrollments.status END,
			    assignment_id = EXCLUDED.assignment_id, assigned_via = EXCLUDED.assigned_via,
			    withdrawn_at = CASE WHEN program_enrollments.status IN ('draft','suspended','withdrawn') THEN NULL ELSE program_enrollments.withdrawn_at END
			RETURNING id`, tenantID, s.programID, studentID, s.assignmentID, s.via).Scan(&enrollmentID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO program_enrollment_sources (tenant_id, enrollment_id, assignment_id)
			VALUES ($1, $2, $3) ON CONFLICT (enrollment_id, assignment_id) DO NOTHING`,
			tenantID, enrollmentID, s.assignmentID); err != nil {
			return err
		}
		if err := HydrateCourseCompletions(ctx, tx, tenantID, enrollmentID); err != nil {
			return err
		}
	}
	// Reconcile drift: drop sources whose grant no longer applies (ended,
	// expired window, or class mismatch), then withdraw active enrollments
	// left without any source.
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM program_enrollment_sources s
		USING program_assignments pa, program_enrollments e, students st
		WHERE s.assignment_id = pa.id AND s.enrollment_id = e.id
		  AND e.tenant_id = $1 AND e.student_id = $2 AND st.id = e.student_id
		  AND `+sourceIsStale,
		tenantID, studentID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE program_enrollments e
		SET status = 'withdrawn', withdrawn_at = now()
		WHERE e.tenant_id = $1 AND e.student_id = $2 AND e.status = 'active'
		  AND NOT EXISTS (SELECT 1 FROM program_enrollment_sources s WHERE s.enrollment_id = e.id)`,
		tenantID, studentID); err != nil {
		return err
	}
	return tx.Commit()
}

type MyCourseRow struct {
	ID               string  `json:"id"`
	Title            string  `json:"title"`
	Description      *string `json:"description"`
	TotalLessons     int     `json:"totalLessons"`
	CompletedLessons int     `json:"completedLessons"`
	// Sequential gating. Locked courses stay in the list so the student can see
	// what is coming and what unblocks it; BlockedBy names the prerequisite.
	Unlocked  bool    `json:"unlocked"`
	BlockedBy *string `json:"blockedBy"`
}

// reachableCourseCondition is the ONE gate for what a student may open:
// published courses linked as items of published programs they're enrolled in
// (active, or completed so finished programs stay reviewable). Sequential
// sections expose an item only after every earlier required item in that
// section is completed; always_open sections expose everything.
//
// listMyCourses deliberately does NOT use this: it uses courseGate.Enrolled +
// courseGate.Unlocked separately so a locked course is listed as locked.
// courseReachable / lessonReachable keep the strict composition.
var courseGate = programsmodule.StudentGateFor("course", "c")

var reachableCourseCondition = courseGate.Reachable

// listMyCourses returns every ENROLLED course — locked ones included, flagged.
func listMyCourses(ctx context.Context, db *sql.DB, tenantID, studentID string) ([]MyCourseRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT c.id, c.title, c.description,
		       (SELECT COUNT(*) FROM course_lessons l
		        JOIN course_modules m ON m.id = l.module_id
		        WHERE m.course_id = c.id) AS total_lessons,
		       (SELECT COUNT(*) FROM course_progress p
		        WHERE p.course_id = c.id AND p.student_id = $2 AND p.completed) AS completed_lessons,
		       `+courseGate.Unlocked+` AS unlocked,
		       `+courseGate.BlockedBy+` AS blocked_by
		FROM courses c
		WHERE c.tenant_id = $1 AND `+courseGate.Enrolled+`
		ORDER BY unlocked DESC, c.title`, tenantID, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MyCourseRow{}
	for rows.Next() {
		var c MyCourseRow
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.TotalLessons, &c.CompletedLessons,
			&c.Unlocked, &c.BlockedBy); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func courseReachable(ctx context.Context, db *sql.DB, tenantID, studentID, courseID string) (bool, error) {
	var one int
	err := db.QueryRowContext(ctx,
		`SELECT 1 FROM courses c WHERE c.id = $3 AND c.tenant_id = $1 AND `+reachableCourseCondition,
		tenantID, studentID, courseID,
	).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// lessonReachable returns the lesson's content_type when the lesson belongs
// to a course the student may access; empty string otherwise.
func lessonReachable(ctx context.Context, db *sql.DB, tenantID, studentID, lessonID string) (contentType, courseID string, err error) {
	err = db.QueryRowContext(ctx, `
		SELECT l.content_type, m.course_id
		FROM course_lessons l
		JOIN course_modules m ON m.id = l.module_id
		JOIN courses c ON c.id = m.course_id
		WHERE l.id = $3 AND l.tenant_id = $1 AND `+reachableCourseCondition,
		tenantID, studentID, lessonID,
	).Scan(&contentType, &courseID)
	if err == sql.ErrNoRows {
		return "", "", nil
	}
	return contentType, courseID, err
}

type ProgressRow struct {
	LessonID    string  `json:"lessonId"`
	Completed   bool    `json:"completed"`
	CompletedAt *string `json:"completedAt"`
}

type SubmissionRow struct {
	ID          string  `json:"id"`
	LessonID    string  `json:"lessonId"`
	FileURL     string  `json:"fileUrl"`
	FileName    string  `json:"fileName"`
	Note        *string `json:"note"`
	Status      string  `json:"status"`
	ReviewNote  *string `json:"reviewNote"`
	SubmittedAt string  `json:"submittedAt"`
}

func loadStudentCourseState(ctx context.Context, db *sql.DB, tenantID, studentID, courseID string) ([]ProgressRow, []SubmissionRow, error) {
	progress := []ProgressRow{}
	rows, err := db.QueryContext(ctx, `
		SELECT lesson_id, completed, completed_at::text
		FROM course_progress
		WHERE tenant_id = $1 AND student_id = $2 AND course_id = $3`,
		tenantID, studentID, courseID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p ProgressRow
		if err := rows.Scan(&p.LessonID, &p.Completed, &p.CompletedAt); err != nil {
			return nil, nil, err
		}
		progress = append(progress, p)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	// Latest submission per assignment lesson in this course.
	subs := []SubmissionRow{}
	srows, err := db.QueryContext(ctx, `
		SELECT DISTINCT ON (cas.lesson_id)
		       cas.id, cas.lesson_id, cas.file_url, cas.file_name, cas.note,
		       cas.status, cas.review_note, cas.submitted_at::text
		FROM course_assignment_submissions cas
		JOIN course_lessons l ON l.id = cas.lesson_id
		JOIN course_modules m ON m.id = l.module_id
		WHERE cas.tenant_id = $1 AND cas.student_id = $2 AND m.course_id = $3
		ORDER BY cas.lesson_id, cas.submitted_at DESC`,
		tenantID, studentID, courseID)
	if err != nil {
		return nil, nil, err
	}
	defer srows.Close()
	for srows.Next() {
		var s SubmissionRow
		if err := srows.Scan(&s.ID, &s.LessonID, &s.FileURL, &s.FileName, &s.Note, &s.Status, &s.ReviewNote, &s.SubmittedAt); err != nil {
			return nil, nil, err
		}
		subs = append(subs, s)
	}
	return progress, subs, srows.Err()
}

func insertSubmission(ctx context.Context, db *sql.DB, tenantID, lessonID, studentID, fileURL, fileName string, fileSize int64, mimeType, note string) (string, error) {
	var id string
	err := db.QueryRowContext(ctx, `
		INSERT INTO course_assignment_submissions
		    (tenant_id, lesson_id, student_id, file_url, file_name, file_size, mime_type, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''))
		RETURNING id`,
		tenantID, lessonID, studentID, fileURL, fileName, fileSize, mimeType, note,
	).Scan(&id)
	return id, err
}
