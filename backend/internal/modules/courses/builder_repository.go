package courses

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

// Row shapes for the authoring (builder) surface. One course = modules →
// lessons, plus flat resources.

type ModuleRow struct {
	ID          string      `json:"id"`
	Title       string      `json:"title"`
	Description *string     `json:"description"`
	SortOrder   int         `json:"sortOrder"`
	Lessons     []LessonRow `json:"lessons"`
}

type LessonRow struct {
	ID                string  `json:"id"`
	ModuleID          string  `json:"moduleId"`
	Title             string  `json:"title"`
	ContentType       string  `json:"contentType"`
	Content           *string `json:"content"`
	ContentURL        *string `json:"contentUrl"`
	DurationMinutes   *int    `json:"durationMinutes"`
	CompletionMode    string  `json:"completionMode"`
	MinViewMinutes    *int    `json:"minViewMinutes"`
	HideVideoControls bool    `json:"hideVideoControls"`
	SortOrder         int     `json:"sortOrder"`
}

type ResourceRow struct {
	ID           string  `json:"id"`
	LessonID     *string `json:"lessonId"`
	Title        string  `json:"title"`
	ResourceType string  `json:"resourceType"`
	URL          string  `json:"url"`
	FileSize     *int64  `json:"fileSize"`
	MimeType     *string `json:"mimeType"`
}

type CourseDetail struct {
	CourseRow
	SubjectID  *string       `json:"subjectId"`
	GradeLevel *string       `json:"gradeLevel"`
	Modules    []ModuleRow   `json:"modules"`
	Resources  []ResourceRow `json:"resources"`
}

func loadCourseDetail(ctx context.Context, db *sql.DB, tenantID, courseID string) (*CourseDetail, error) {
	var d CourseDetail
	err := db.QueryRowContext(ctx, `
		SELECT id, title, description, subject_id, grade_level, status, published_at::text, created_at::text
		FROM courses WHERE id = $1 AND tenant_id = $2`,
		courseID, tenantID,
	).Scan(&d.ID, &d.Title, &d.Description, &d.SubjectID, &d.GradeLevel, &d.Status, &d.PublishedAt, &d.CreatedAt)
	if err != nil {
		return nil, err
	}

	d.Modules = []ModuleRow{}
	rows, err := db.QueryContext(ctx, `
		SELECT id, title, description, sort_order
		FROM course_modules WHERE course_id = $1 AND tenant_id = $2
		ORDER BY sort_order, id`, courseID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	moduleIdx := map[string]int{}
	for rows.Next() {
		var m ModuleRow
		if err := rows.Scan(&m.ID, &m.Title, &m.Description, &m.SortOrder); err != nil {
			return nil, err
		}
		m.Lessons = []LessonRow{}
		moduleIdx[m.ID] = len(d.Modules)
		d.Modules = append(d.Modules, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	lrows, err := db.QueryContext(ctx, `
		SELECT l.id, l.module_id, l.title, l.content_type, l.content, l.content_url,
		       l.duration_minutes, l.completion_mode, l.min_view_minutes, l.hide_video_controls, l.sort_order
		FROM course_lessons l
		JOIN course_modules m ON m.id = l.module_id
		WHERE m.course_id = $1 AND l.tenant_id = $2
		ORDER BY l.sort_order, l.id`, courseID, tenantID)
	if err != nil {
		return nil, err
	}
	defer lrows.Close()
	for lrows.Next() {
		var l LessonRow
		if err := lrows.Scan(&l.ID, &l.ModuleID, &l.Title, &l.ContentType, &l.Content, &l.ContentURL,
			&l.DurationMinutes, &l.CompletionMode, &l.MinViewMinutes, &l.HideVideoControls, &l.SortOrder); err != nil {
			return nil, err
		}
		if idx, ok := moduleIdx[l.ModuleID]; ok {
			d.Modules[idx].Lessons = append(d.Modules[idx].Lessons, l)
		}
	}
	if err := lrows.Err(); err != nil {
		return nil, err
	}

	d.Resources = []ResourceRow{}
	rrows, err := db.QueryContext(ctx, `
		SELECT id, lesson_id, title, resource_type, url, file_size, mime_type
		FROM course_resources WHERE course_id = $1 AND tenant_id = $2
		ORDER BY created_at, id`, courseID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rrows.Close()
	for rrows.Next() {
		var res ResourceRow
		if err := rrows.Scan(&res.ID, &res.LessonID, &res.Title, &res.ResourceType, &res.URL, &res.FileSize, &res.MimeType); err != nil {
			return nil, err
		}
		d.Resources = append(d.Resources, res)
	}
	return &d, rrows.Err()
}

// courseExists verifies the course belongs to the tenant (authoring guard).
func courseExists(ctx context.Context, db *sql.DB, tenantID, courseID string) (bool, error) {
	var one int
	err := db.QueryRowContext(ctx,
		`SELECT 1 FROM courses WHERE id = $1 AND tenant_id = $2`, courseID, tenantID,
	).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func insertModule(ctx context.Context, db *sql.DB, tenantID, courseID, title, description string) (string, error) {
	var id string
	err := db.QueryRowContext(ctx, `
		INSERT INTO course_modules (tenant_id, course_id, title, description, sort_order)
		SELECT $1, $2, $3, NULLIF($4, ''),
		       COALESCE((SELECT MAX(sort_order) + 1 FROM course_modules WHERE course_id = $2), 0)
		RETURNING id`,
		tenantID, courseID, title, description,
	).Scan(&id)
	return id, err
}

func insertLesson(ctx context.Context, db *sql.DB, tenantID, moduleID, title, contentType string) (string, error) {
	// The module join enforces tenant scope for the parent.
	var id string
	err := db.QueryRowContext(ctx, `
		INSERT INTO course_lessons (tenant_id, module_id, title, content_type, sort_order)
		SELECT m.tenant_id, m.id, $3, $4,
		       COALESCE((SELECT MAX(sort_order) + 1 FROM course_lessons WHERE module_id = m.id), 0)
		FROM course_modules m WHERE m.id = $1 AND m.tenant_id = $2
		RETURNING id`,
		moduleID, tenantID, title, contentType,
	).Scan(&id)
	return id, err
}

// updateByID runs a dynamic partial UPDATE on one tenant-scoped row and
// reports whether a row was touched.
func updateByID(ctx context.Context, db *sql.DB, table, id, tenantID string, sets []string, args []any) (bool, error) {
	if len(sets) == 0 {
		return true, nil
	}
	n := len(args)
	q := "UPDATE " + table + " SET " + strings.Join(sets, ", ") + ", updated_at = now()" +
		" WHERE id = $" + strconv.Itoa(n+1) + " AND tenant_id = $" + strconv.Itoa(n+2)
	res, err := db.ExecContext(ctx, q, append(args, id, tenantID)...)
	if err != nil {
		return false, err
	}
	affected, _ := res.RowsAffected()
	return affected > 0, nil
}

func deleteByID(ctx context.Context, db *sql.DB, table, id, tenantID string) (bool, error) {
	res, err := db.ExecContext(ctx,
		"DELETE FROM "+table+" WHERE id = $1 AND tenant_id = $2", id, tenantID)
	if err != nil {
		return false, err
	}
	affected, _ := res.RowsAffected()
	return affected > 0, nil
}

type reorderModule struct {
	ID        string   `json:"id"`
	LessonIDs []string `json:"lessonIds"`
}

// reorderCourse rewrites module order and lesson placement in one tx.
// Modules/lessons not mentioned keep their rows but may end up with
// duplicate sort_orders; the client always sends the complete tree.
func reorderCourse(ctx context.Context, db *sql.DB, tenantID, courseID string, modules []reorderModule) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for mi, m := range modules {
		res, err := tx.ExecContext(ctx, `
			UPDATE course_modules SET sort_order = $1, updated_at = now()
			WHERE id = $2 AND course_id = $3 AND tenant_id = $4`,
			mi, m.ID, courseID, tenantID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return sql.ErrNoRows
		}
		for li, lessonID := range m.LessonIDs {
			// The EXISTS guard pins the lesson's CURRENT module to this
			// course, so a foreign lesson ID can't be pulled in; the target
			// module was already proven in-course by the UPDATE above.
			res, err := tx.ExecContext(ctx, `
				UPDATE course_lessons SET module_id = $1, sort_order = $2, updated_at = now()
				WHERE id = $3 AND tenant_id = $4
				  AND EXISTS (
				      SELECT 1 FROM course_modules pm
				      WHERE pm.id = course_lessons.module_id AND pm.course_id = $5
				  )`,
				m.ID, li, lessonID, tenantID, courseID)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return sql.ErrNoRows
			}
		}
	}
	return tx.Commit()
}

func insertResource(ctx context.Context, db *sql.DB, tenantID, courseID string, lessonID *string, title, resourceType, url string, fileSize *int64, mimeType *string) (string, error) {
	var id string
	err := db.QueryRowContext(ctx, `
		INSERT INTO course_resources (tenant_id, course_id, lesson_id, title, resource_type, url, file_size, mime_type)
		SELECT $1, c.id, $3, $4, $5, $6, $7, $8
		FROM courses c
		WHERE c.id = $2 AND c.tenant_id = $1
		  AND ($3::uuid IS NULL OR EXISTS (
		      SELECT 1 FROM course_lessons l
		      JOIN course_modules m ON m.id = l.module_id
		      WHERE l.id = $3 AND l.tenant_id = $1 AND m.course_id = c.id
		  ))
		RETURNING id`,
		tenantID, courseID, lessonID, title, resourceType, url, fileSize, mimeType,
	).Scan(&id)
	return id, err
}

type coursePublishCounts struct {
	modules           int
	lessons           int
	emptyModules      int
	incompleteLessons int
}

func coursePublishFields(counts coursePublishCounts) map[string]string {
	fields := map[string]string{}
	if counts.modules == 0 {
		fields["modules"] = "Course must have at least one module"
	}
	if counts.lessons == 0 {
		fields["lessons"] = "Course must have at least one lesson"
	}
	if counts.emptyModules > 0 {
		fields["modules"] = "Every module must have at least one lesson"
	}
	if counts.incompleteLessons > 0 {
		fields["lessons"] = "Every lesson must have complete content and a valid completion mode"
	}
	return fields
}

func coursePublishValidation(ctx context.Context, db *sql.DB, tenantID, courseID string) (string, map[string]string, error) {
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM courses WHERE id = $1 AND tenant_id = $2`, courseID, tenantID).Scan(&status); err == sql.ErrNoRows {
		return "", nil, nil
	} else if err != nil {
		return "", nil, err
	}
	if status != "draft" {
		return status, nil, nil
	}

	var counts coursePublishCounts
	err := db.QueryRowContext(ctx, `
		SELECT
			COUNT(DISTINCT m.id),
			COUNT(l.id),
			COUNT(DISTINCT m.id) FILTER (WHERE l.id IS NULL),
			COUNT(l.id) FILTER (WHERE
				CASE l.content_type
					WHEN 'text' THEN NULLIF(BTRIM(l.content), '') IS NULL
					WHEN 'video' THEN NULLIF(BTRIM(l.content_url), '') IS NULL
					WHEN 'document' THEN NULLIF(BTRIM(l.content_url), '') IS NULL
					WHEN 'link' THEN NULLIF(BTRIM(l.content_url), '') IS NULL
					WHEN 'assignment' THEN NULLIF(BTRIM(l.content), '') IS NULL
					ELSE TRUE
				END
				OR (l.completion_mode = 'timer' AND COALESCE(l.min_view_minutes, 0) < 1)
				OR (l.completion_mode = 'video_end' AND l.content_type <> 'video')
				OR (l.completion_mode = 'read_through' AND (l.content_type <> 'document' OR COALESCE(l.content_url, '') !~* '\.pdf(\?|#|$)'))
			)
		FROM course_modules m
		LEFT JOIN course_lessons l ON l.module_id = m.id AND l.tenant_id = $1
		WHERE m.course_id = $2 AND m.tenant_id = $1`, tenantID, courseID,
	).Scan(&counts.modules, &counts.lessons, &counts.emptyModules, &counts.incompleteLessons)
	if err != nil {
		return "", nil, err
	}
	return status, coursePublishFields(counts), nil
}
