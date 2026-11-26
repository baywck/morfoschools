package courses

import (
	"context"
	"database/sql"

	programsmodule "morfoschools/backend/internal/modules/programs"
)

// completeLessonAndProject persists lesson evidence, creates the terminal
// Course outcome once all frozen lessons are complete, and projects that
// canonical outcome into every active Program enrollment containing the
// Course. The advisory lock serializes concurrent last-lesson completions.
func completeLessonAndProject(ctx context.Context, tx *sql.Tx, tenantID, studentID, courseID, lessonID string) error {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, tenantID+":"+studentID+":"+courseID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO course_progress (tenant_id, student_id, course_id, lesson_id, completed, completed_at)
		VALUES ($1, $2, $3, $4, true, now())
		ON CONFLICT (tenant_id, student_id, lesson_id) DO UPDATE
		SET completed = true, completed_at = COALESCE(course_progress.completed_at, EXCLUDED.completed_at)`,
		tenantID, studentID, courseID, lessonID); err != nil {
		return err
	}

	var complete bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM course_lessons l JOIN course_modules m ON m.id = l.module_id WHERE m.course_id = $1)
		AND NOT EXISTS (
			SELECT 1 FROM course_lessons l
			JOIN course_modules m ON m.id = l.module_id
			WHERE m.course_id = $1
			  AND NOT EXISTS (
				SELECT 1 FROM course_progress cp
				WHERE cp.tenant_id = $2 AND cp.student_id = $3 AND cp.lesson_id = l.id AND cp.completed
			  )
		)`, courseID, tenantID, studentID).Scan(&complete); err != nil {
		return err
	}
	if !complete {
		return nil
	}

	var completionID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO course_completions (tenant_id, student_id, course_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (tenant_id, student_id, course_id) DO UPDATE SET course_id = EXCLUDED.course_id
		RETURNING id`, tenantID, studentID, courseID).Scan(&completionID); err != nil {
		return err
	}
	return projectCourseCompletion(ctx, tx, tenantID, studentID, courseID, completionID)
}

func projectCourseCompletion(ctx context.Context, tx *sql.Tx, tenantID, studentID, courseID, completionID string) error {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO program_item_progress (
			tenant_id, enrollment_id, program_item_id, student_id, section_id,
			status, result, completed_at, course_completion_id
		)
		SELECT e.tenant_id, e.id, pi.id, e.student_id, pi.section_id,
		       'completed', 'passed', cc.completed_at, cc.id
		FROM program_enrollments e
		JOIN programs p ON p.id = e.program_id AND p.status = 'published'
		JOIN program_items pi ON pi.program_id = e.program_id
		JOIN course_completions cc ON cc.id = $4
		WHERE e.tenant_id = $1 AND e.student_id = $2 AND e.status IN ('active', 'completed')
		  AND pi.item_type = 'course' AND pi.item_id = $3
		ON CONFLICT (tenant_id, enrollment_id, program_item_id) DO UPDATE
		SET status = 'completed', result = 'passed', completed_at = EXCLUDED.completed_at,
		    course_completion_id = EXCLUDED.course_completion_id`,
		tenantID, studentID, courseID, completionID); err != nil {
		return err
	}
	return programsmodule.RecomputeStudentOutcomes(ctx, tx, tenantID, studentID)
}

// reconcileCourseCompletions grants terminal completions to students whose
// existing lesson progress covers every current lesson. Needed on publish:
// completion is normally detected on lesson-completion events, so a draft
// cycle that deletes lessons can leave students silently at 100%.
func reconcileCourseCompletions(ctx context.Context, db *sql.DB, tenantID, courseID string) error {
	rows, err := db.QueryContext(ctx, `
		SELECT DISTINCT cp.student_id
		FROM course_progress cp
		WHERE cp.tenant_id = $1 AND cp.course_id = $2 AND cp.completed
		  AND NOT EXISTS (
			SELECT 1 FROM course_completions cc
			WHERE cc.tenant_id = $1 AND cc.student_id = cp.student_id AND cc.course_id = $2)
		  AND EXISTS (SELECT 1 FROM course_lessons l JOIN course_modules m ON m.id = l.module_id WHERE m.course_id = $2)
		  AND NOT EXISTS (
			SELECT 1 FROM course_lessons l
			JOIN course_modules m ON m.id = l.module_id
			WHERE m.course_id = $2
			  AND NOT EXISTS (
				SELECT 1 FROM course_progress done
				WHERE done.tenant_id = $1 AND done.student_id = cp.student_id
				  AND done.lesson_id = l.id AND done.completed))`,
		tenantID, courseID)
	if err != nil {
		return err
	}
	var studentIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		studentIDs = append(studentIDs, id)
	}
	rows.Close()
	for _, studentID := range studentIDs {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		var completionID string
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO course_completions (tenant_id, student_id, course_id)
			VALUES ($1, $2, $3)
			ON CONFLICT (tenant_id, student_id, course_id) DO UPDATE SET course_id = EXCLUDED.course_id
			RETURNING id`, tenantID, studentID, courseID).Scan(&completionID); err != nil {
			tx.Rollback()
			return err
		}
		if err := projectCourseCompletion(ctx, tx, tenantID, studentID, courseID, completionID); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// hydrateCourseCompletions projects outcomes earned before a student joined a
// Program. Course completion is student+Course canonical evidence, so reuse
// across Programs is intentional.
func HydrateCourseCompletions(ctx context.Context, tx *sql.Tx, tenantID, enrollmentID string) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT cc.student_id, cc.course_id, cc.id
		FROM program_enrollments e
		JOIN program_items pi ON pi.program_id = e.program_id AND pi.item_type = 'course'
		JOIN course_completions cc ON cc.tenant_id = e.tenant_id AND cc.student_id = e.student_id AND cc.course_id = pi.item_id
		WHERE e.id = $1 AND e.tenant_id = $2`, enrollmentID, tenantID)
	if err != nil {
		return err
	}
	type outcome struct{ studentID, courseID, completionID string }
	var outcomes []outcome
	for rows.Next() {
		var o outcome
		if err := rows.Scan(&o.studentID, &o.courseID, &o.completionID); err != nil {
			rows.Close()
			return err
		}
		outcomes = append(outcomes, o)
	}
	rows.Close()
	for _, o := range outcomes {
		if err := projectCourseCompletion(ctx, tx, tenantID, o.studentID, o.courseID, o.completionID); err != nil {
			return err
		}
	}
	return nil
}
