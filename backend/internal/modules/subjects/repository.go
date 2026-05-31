package subjects

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Count(ctx context.Context, tenantID string, filter ListFilter) (int, error) {
	query := `SELECT COUNT(*) FROM subjects WHERE tenant_id = $1`
	args := []any{tenantID}
	argIdx := 2
	applySubjectFilters(&query, &args, &argIdx, filter)

	var total int
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

func (r *Repository) List(ctx context.Context, tenantID string, filter ListFilter) ([]SubjectRow, error) {
	query := `SELECT id, code, name, description, status, created_at FROM subjects WHERE tenant_id = $1`
	args := []any{tenantID}
	argIdx := 2
	applySubjectFilters(&query, &args, &argIdx, filter)
	query += ` ORDER BY name ASC LIMIT $` + strconv.Itoa(argIdx) + ` OFFSET $` + strconv.Itoa(argIdx+1)
	args = append(args, filter.Limit, filter.Offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subjects []SubjectRow
	for rows.Next() {
		var s SubjectRow
		if err := rows.Scan(&s.ID, &s.Code, &s.Name, &s.Description, &s.Status, &s.CreatedAt); err != nil {
			continue
		}
		subjects = append(subjects, s)
	}
	return subjects, nil
}

func (r *Repository) ActiveNameOrCodeExists(ctx context.Context, tenantID, name, code string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM subjects WHERE tenant_id = $1 AND (lower(name) = lower($2) OR code = $3) AND status != 'archived')`, tenantID, name, code).Scan(&exists)
	return exists, err
}

func (r *Repository) ActiveNameOrCodeExistsExcept(ctx context.Context, tenantID, subjectID, name, code string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM subjects WHERE tenant_id = $1 AND id != $2 AND (lower(name) = lower($3) OR code = $4) AND status != 'archived')`, tenantID, subjectID, name, code).Scan(&exists)
	return exists, err
}

func (r *Repository) Exists(ctx context.Context, tenantID, subjectID string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM subjects WHERE id = $1 AND tenant_id = $2)`, subjectID, tenantID).Scan(&exists)
	return exists, err
}

func (r *Repository) Create(ctx context.Context, tenantID string, input CreateInput, code string) (CreatedSubject, error) {
	var subjectID string
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO subjects (tenant_id, code, name, description, status) VALUES ($1, $2, $3, NULLIF($4,''), 'active') RETURNING id`,
		tenantID, code, input.Name, strings.TrimSpace(input.Description),
	).Scan(&subjectID)
	if err != nil {
		return CreatedSubject{}, err
	}
	return CreatedSubject{ID: subjectID, Code: code, Name: input.Name, Status: "active"}, nil
}

func (r *Repository) UpdateName(ctx context.Context, subjectID, name, code string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE subjects SET name = $1, code = $2, updated_at = now() WHERE id = $3`, name, code, subjectID)
	return err
}

func (r *Repository) UpdateDescription(ctx context.Context, subjectID, description string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE subjects SET description = NULLIF($1,''), updated_at = now() WHERE id = $2`, strings.TrimSpace(description), subjectID)
	return err
}

func (r *Repository) UpdateStatus(ctx context.Context, subjectID, status string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE subjects SET status = $1, updated_at = now() WHERE id = $2`, status, subjectID)
	return err
}

func (r *Repository) Archive(ctx context.Context, subjectID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE subjects SET status = 'archived', updated_at = now() WHERE id = $1`, subjectID)
	return err
}

func (r *Repository) ListTeachers(ctx context.Context, tenantID, subjectID string) ([]TeacherRef, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT u.id, u.display_name FROM teacher_subjects ts
		 JOIN teachers t ON t.id = ts.teacher_id
		 JOIN users u ON u.id = t.user_id
		 WHERE ts.tenant_id = $1 AND ts.subject_id = $2 AND ts.status = 'active'
		 ORDER BY u.display_name`,
		tenantID, subjectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var teachers []TeacherRef
	for rows.Next() {
		var t TeacherRef
		if err := rows.Scan(&t.ID, &t.DisplayName); err != nil {
			continue
		}
		teachers = append(teachers, t)
	}
	if teachers == nil {
		teachers = []TeacherRef{}
	}
	return teachers, nil
}

func applySubjectFilters(query *string, args *[]any, argIdx *int, filter ListFilter) {
	if filter.Search != "" {
		*query += ` AND (name ILIKE $` + strconv.Itoa(*argIdx) + ` OR COALESCE(code,'') ILIKE $` + strconv.Itoa(*argIdx) + `)`
		*args = append(*args, "%"+filter.Search+"%")
		*argIdx++
	}
	if filter.Status != "" {
		*query += ` AND status = $` + strconv.Itoa(*argIdx)
		*args = append(*args, filter.Status)
		*argIdx++
	}
}
