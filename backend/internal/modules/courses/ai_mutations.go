package courses

// AI-agent mutation services for the course-builder chat agent. Contract
// (mirrors blueprints/exams *ByAI conventions): one transaction per call, an
// in-tx draft/tenant re-check, and an in-tx audit_events row with
// actor_type='ai_agent'. Field-level validation happens deterministically in
// the app tool layer BEFORE these are called; this layer enforces the
// invariants that must hold at write time regardless of caller.

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"morfoschools/backend/internal/platform/aiaudit"
)

// ErrCourseNotDraft is returned when an AI mutation targets a published or
// archived course; the tool layer maps it to a rejected result.
var ErrCourseNotDraft = errors.New("course is not draft")

// LoadCourseDetailForAI exposes the full builder tree (modules + lessons +
// resources) for the agent's outline/positional addressing.
func LoadCourseDetailForAI(ctx context.Context, db *sql.DB, tenantID, courseID string) (*CourseDetail, error) {
	return loadCourseDetail(ctx, db, tenantID, courseID)
}

// requireDraftCourseTx locks the course row and verifies tenant + draft.
func requireDraftCourseTx(ctx context.Context, tx *sql.Tx, tenantID, courseID string) error {
	var status string
	err := tx.QueryRowContext(ctx,
		`SELECT status FROM courses WHERE id = $1 AND tenant_id = $2 FOR UPDATE`,
		courseID, tenantID).Scan(&status)
	if err == sql.ErrNoRows {
		return sql.ErrNoRows
	}
	if err != nil {
		return err
	}
	if status != "draft" {
		return ErrCourseNotDraft
	}
	return nil
}

type AICreateCourseInput struct {
	TenantID    string
	ActorID     string
	Title       string
	Description string
	SubjectID   string
	GradeLevel  string
	Audit       aiaudit.Audit
}

func CreateCourseByAI(ctx context.Context, db *sql.DB, in AICreateCourseInput) (string, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var courseID string
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO courses (tenant_id, title, description, subject_id, grade_level, created_by, owner_user_id, status)
		 VALUES ($1, $2, NULLIF($3,''), NULLIF($4,'')::uuid, NULLIF($5,''), $6, $6, 'draft') RETURNING id`,
		in.TenantID, strings.TrimSpace(in.Title), strings.TrimSpace(in.Description), in.SubjectID, strings.TrimSpace(in.GradeLevel), in.ActorID,
	).Scan(&courseID); err != nil {
		return "", err
	}
	if err := aiaudit.Insert(ctx, tx, in.Audit, "courses.course.created_by_ai", "course", courseID); err != nil {
		return "", err
	}
	return courseID, tx.Commit()
}

type AIModuleCreate struct {
	Title       string
	Description string
}

// CreateModulesByAI appends modules in the given order.
func CreateModulesByAI(ctx context.Context, db *sql.DB, tenantID, courseID string, mods []AIModuleCreate, audit aiaudit.Audit) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := requireDraftCourseTx(ctx, tx, tenantID, courseID); err != nil {
		return 0, err
	}
	for _, m := range mods {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO course_modules (tenant_id, course_id, title, description, sort_order)
			SELECT $1, $2, $3, NULLIF($4, ''),
			       COALESCE((SELECT MAX(sort_order) + 1 FROM course_modules WHERE course_id = $2), 0)`,
			tenantID, courseID, strings.TrimSpace(m.Title), strings.TrimSpace(m.Description)); err != nil {
			return 0, err
		}
	}
	if err := aiaudit.Insert(ctx, tx, audit, "courses.modules.created_by_ai", "course", courseID); err != nil {
		return 0, err
	}
	return len(mods), tx.Commit()
}

type AILessonCreate struct {
	Title             string
	ContentType       string
	Content           string
	ContentURL        string
	CompletionMode    string
	MinViewMinutes    int
	DurationMinutes   int
	HideVideoControls bool
}

// CreateLessonsByAI appends fully-specified lessons to one module. The module
// must belong to the (draft) course — enforced by the parent join.
func CreateLessonsByAI(ctx context.Context, db *sql.DB, tenantID, courseID, moduleID string, lessons []AILessonCreate, audit aiaudit.Audit) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := requireDraftCourseTx(ctx, tx, tenantID, courseID); err != nil {
		return 0, err
	}
	for _, l := range lessons {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO course_lessons (tenant_id, module_id, title, content_type, content, content_url,
			                            completion_mode, min_view_minutes, duration_minutes, hide_video_controls, sort_order)
			SELECT m.tenant_id, m.id, $4, $5, NULLIF($6,''), NULLIF($7,''),
			       $8, NULLIF($9, 0), NULLIF($10, 0), $11,
			       COALESCE((SELECT MAX(sort_order) + 1 FROM course_lessons WHERE module_id = m.id), 0)
			FROM course_modules m WHERE m.id = $1 AND m.tenant_id = $2 AND m.course_id = $3`,
			moduleID, tenantID, courseID,
			strings.TrimSpace(l.Title), l.ContentType, l.Content, strings.TrimSpace(l.ContentURL),
			l.CompletionMode, l.MinViewMinutes, l.DurationMinutes, l.HideVideoControls)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return 0, sql.ErrNoRows
		}
	}
	if err := aiaudit.Insert(ctx, tx, audit, "courses.lessons.created_by_ai", "course_module", moduleID); err != nil {
		return 0, err
	}
	return len(lessons), tx.Commit()
}

type AILessonPatch struct {
	Title             *string
	ContentType       *string
	Content           *string
	ContentURL        *string
	CompletionMode    *string
	MinViewMinutes    *int
	DurationMinutes   *int
	HideVideoControls *bool
}

// UpdateLessonByAI applies a partial update to one lesson of the draft course.
func UpdateLessonByAI(ctx context.Context, db *sql.DB, tenantID, courseID, lessonID string, patch AILessonPatch, audit aiaudit.Audit) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := requireDraftCourseTx(ctx, tx, tenantID, courseID); err != nil {
		return err
	}
	sets := []string{}
	args := []any{}
	add := func(col string, val any) {
		args = append(args, val)
		sets = append(sets, col+" = $"+strconv.Itoa(len(args)))
	}
	if patch.Title != nil {
		add("title", strings.TrimSpace(*patch.Title))
	}
	if patch.ContentType != nil {
		add("content_type", *patch.ContentType)
	}
	if patch.Content != nil {
		add("content", *patch.Content)
	}
	if patch.ContentURL != nil {
		add("content_url", strings.TrimSpace(*patch.ContentURL))
	}
	if patch.CompletionMode != nil {
		add("completion_mode", *patch.CompletionMode)
	}
	if patch.MinViewMinutes != nil {
		add("min_view_minutes", *patch.MinViewMinutes)
	}
	if patch.DurationMinutes != nil {
		add("duration_minutes", *patch.DurationMinutes)
	}
	if patch.HideVideoControls != nil {
		add("hide_video_controls", *patch.HideVideoControls)
	}
	if len(sets) == 0 {
		return tx.Commit()
	}
	n := len(args)
	// Parent join pins the lesson to this course; a foreign lesson id is a no-row.
	q := `UPDATE course_lessons SET ` + strings.Join(sets, ", ") + `, updated_at = now()
		WHERE id = $` + strconv.Itoa(n+1) + ` AND tenant_id = $` + strconv.Itoa(n+2) + `
		  AND EXISTS (SELECT 1 FROM course_modules m WHERE m.id = course_lessons.module_id AND m.course_id = $` + strconv.Itoa(n+3) + `)`
	res, err := tx.ExecContext(ctx, q, append(args, lessonID, tenantID, courseID)...)
	if err != nil {
		return err
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return sql.ErrNoRows
	}
	if err := aiaudit.Insert(ctx, tx, audit, "courses.lesson.updated_by_ai", "course_lesson", lessonID); err != nil {
		return err
	}
	return tx.Commit()
}
