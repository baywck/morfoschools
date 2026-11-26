package programs

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

type ProgramRepository struct {
	db *sql.DB
}

func NewProgramRepository(db *sql.DB) *ProgramRepository {
	return &ProgramRepository{db: db}
}

func (r *ProgramRepository) Count(ctx context.Context, tenantID string, filter ProgramListFilter) (int, error) {
	query := `SELECT COUNT(*) FROM programs WHERE tenant_id = $1`
	args := []any{tenantID}
	argIdx := 2
	applyProgramFilters(&query, &args, &argIdx, filter)

	var total int
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

func (r *ProgramRepository) List(ctx context.Context, tenantID string, filter ProgramListFilter) ([]ProgramRow, error) {
	query := `SELECT id, title, description, kind, status, grade_level, published_at, created_at FROM programs WHERE tenant_id = $1`
	args := []any{tenantID}
	argIdx := 2
	applyProgramFilters(&query, &args, &argIdx, filter)
	query += ` ORDER BY created_at DESC LIMIT $` + strconv.Itoa(argIdx) + ` OFFSET $` + strconv.Itoa(argIdx+1)
	args = append(args, filter.Limit, filter.Offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var programs []ProgramRow
	for rows.Next() {
		var p ProgramRow
		if err := rows.Scan(&p.ID, &p.Title, &p.Description, &p.Kind, &p.Status, &p.GradeLevel, &p.PublishedAt, &p.CreatedAt); err != nil {
			continue
		}
		programs = append(programs, p)
	}
	return programs, nil
}

func (r *ProgramRepository) Exists(ctx context.Context, tenantID, programID string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM programs WHERE id = $1 AND tenant_id = $2)`, programID, tenantID).Scan(&exists)
	return exists, err
}

func (r *ProgramRepository) Create(ctx context.Context, tenantID string, input CreateProgramInput) (CreatedProgram, error) {
	var programID string
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO programs (tenant_id, title, description, kind, status, grade_level, subject_id, created_by, owner_user_id)
		 VALUES ($1, $2, NULLIF($3,''), $4, 'draft', NULLIF($5,''), NULLIF($6,'')::uuid, $7, $7) RETURNING id`,
		tenantID, input.Title, strings.TrimSpace(input.Description), input.Kind, strings.TrimSpace(input.GradeLevel), input.SubjectID, input.UserID,
	).Scan(&programID)
	if err != nil {
		return CreatedProgram{}, err
	}
	return CreatedProgram{ID: programID, Title: input.Title, Kind: input.Kind, Status: "draft"}, nil
}

func (r *ProgramRepository) UpdateTitle(ctx context.Context, programID, title string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE programs SET title = $1, updated_at = now() WHERE id = $2`, strings.TrimSpace(title), programID)
	return err
}

func (r *ProgramRepository) UpdateDescription(ctx context.Context, programID, description string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE programs SET description = NULLIF($1,''), updated_at = now() WHERE id = $2`, strings.TrimSpace(description), programID)
	return err
}

func (r *ProgramRepository) UpdateKind(ctx context.Context, programID, kind string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE programs SET kind = $1, updated_at = now() WHERE id = $2`, kind, programID)
	return err
}

func (r *ProgramRepository) UpdateGradeLevel(ctx context.Context, programID, gradeLevel string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE programs SET grade_level = NULLIF($1,''), updated_at = now() WHERE id = $2`, strings.TrimSpace(gradeLevel), programID)
	return err
}

func (r *ProgramRepository) Publish(ctx context.Context, programID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE programs SET status = 'published', published_at = now(), updated_at = now() WHERE id = $1`, programID)
	return err
}

// Unpublish returns a program to draft. Enrollments and per-item progress are
// deliberately left untouched: republishing must restore students exactly
// where they were, and the reachable* gates already hide a non-published
// program's content on their own.
func (r *ProgramRepository) Unpublish(ctx context.Context, programID string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE programs SET status = 'draft', published_at = NULL, updated_at = now()
		  WHERE id = $1 AND status = 'published'`, programID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (r *ProgramRepository) Archive(ctx context.Context, programID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE programs SET status = 'archived', archived_at = now(), updated_at = now() WHERE id = $1`, programID)
	return err
}

func applyProgramFilters(query *string, args *[]any, argIdx *int, filter ProgramListFilter) {
	if filter.OwnerUserID != "" {
		*query += ` AND owner_user_id = $` + strconv.Itoa(*argIdx)
		*args = append(*args, filter.OwnerUserID)
		*argIdx++
	}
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
