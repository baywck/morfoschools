package courses

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

type CourseRepository struct {
	db *sql.DB
}

func NewCourseRepository(db *sql.DB) *CourseRepository {
	return &CourseRepository{db: db}
}

func (r *CourseRepository) Count(ctx context.Context, tenantID string, filter CourseListFilter) (int, error) {
	query := `SELECT COUNT(*) FROM courses WHERE tenant_id = $1`
	args := []any{tenantID}
	argIdx := 2
	applyCourseFilters(&query, &args, &argIdx, filter)

	var total int
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

func (r *CourseRepository) List(ctx context.Context, tenantID string, filter CourseListFilter) ([]CourseRow, error) {
	query := `SELECT id, title, description, status, grade_level, published_at, created_at FROM courses WHERE tenant_id = $1`
	args := []any{tenantID}
	argIdx := 2
	applyCourseFilters(&query, &args, &argIdx, filter)
	query += ` ORDER BY created_at DESC LIMIT $` + strconv.Itoa(argIdx) + ` OFFSET $` + strconv.Itoa(argIdx+1)
	args = append(args, filter.Limit, filter.Offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var courses []CourseRow
	for rows.Next() {
		var c CourseRow
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.Status, &c.GradeLevel, &c.PublishedAt, &c.CreatedAt); err != nil {
			continue
		}
		courses = append(courses, c)
	}
	return courses, nil
}

func (r *CourseRepository) Exists(ctx context.Context, tenantID, courseID string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM courses WHERE id = $1 AND tenant_id = $2)`, courseID, tenantID).Scan(&exists)
	return exists, err
}

func (r *CourseRepository) Create(ctx context.Context, tenantID string, input CreateCourseInput) (CreatedCourse, error) {
	var courseID string
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO courses (tenant_id, title, description, subject_id, grade_level, created_by, owner_user_id, status)
		 VALUES ($1, $2, NULLIF($3,''), NULLIF($4,'')::uuid, NULLIF($5,''), $6, $6, 'draft') RETURNING id`,
		tenantID, input.Title, strings.TrimSpace(input.Description), input.SubjectID, strings.TrimSpace(input.GradeLevel), input.UserID,
	).Scan(&courseID)
	if err != nil {
		return CreatedCourse{}, err
	}
	return CreatedCourse{ID: courseID, Title: input.Title, Status: "draft"}, nil
}

func (r *CourseRepository) UpdateTitle(ctx context.Context, tenantID, courseID, title string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE courses SET title = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, strings.TrimSpace(title), courseID, tenantID)
	return err
}

func (r *CourseRepository) UpdateDescription(ctx context.Context, tenantID, courseID, description string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE courses SET description = NULLIF($1,''), updated_at = now() WHERE id = $2 AND tenant_id = $3`, strings.TrimSpace(description), courseID, tenantID)
	return err
}

func (r *CourseRepository) UpdateGradeLevel(ctx context.Context, tenantID, courseID, gradeLevel string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE courses SET grade_level = NULLIF($1,''), updated_at = now() WHERE id = $2 AND tenant_id = $3`, strings.TrimSpace(gradeLevel), courseID, tenantID)
	return err
}

func (r *CourseRepository) Publish(ctx context.Context, tenantID, courseID string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE courses SET status = 'published', published_at = now(), updated_at = now()
		WHERE id = $1 AND tenant_id = $2 AND status = 'draft'`, courseID, tenantID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (r *CourseRepository) Unpublish(ctx context.Context, tenantID, courseID string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE courses SET status = 'draft', published_at = NULL, updated_at = now()
		WHERE id = $1 AND tenant_id = $2 AND status = 'published'`, courseID, tenantID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (r *CourseRepository) ReferencedByPublishedProgram(ctx context.Context, tenantID, courseID string) (bool, error) {
	var ref bool
	err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM program_items pi
			JOIN programs p ON p.id = pi.program_id AND p.status = 'published'
			WHERE pi.tenant_id = $1 AND pi.item_type = 'course' AND pi.item_id = $2)`,
		tenantID, courseID).Scan(&ref)
	return ref, err
}

func (r *CourseRepository) Archive(ctx context.Context, tenantID, courseID string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE courses SET status = 'archived', archived_at = now(), updated_at = now()
		WHERE id = $1 AND tenant_id = $2 AND status <> 'archived'`, courseID, tenantID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func applyCourseFilters(query *string, args *[]any, argIdx *int, filter CourseListFilter) {
	if filter.Search != "" {
		*query += ` AND (title ILIKE $` + strconv.Itoa(*argIdx) + `)`
		*args = append(*args, "%"+filter.Search+"%")
		*argIdx++
	}
	if filter.Status != "" {
		*query += ` AND status = $` + strconv.Itoa(*argIdx)
		*args = append(*args, filter.Status)
		*argIdx++
	}
}
