package academic

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

type AcademicYearRepository struct {
	db *sql.DB
}

func NewAcademicYearRepository(db *sql.DB) *AcademicYearRepository {
	return &AcademicYearRepository{db: db}
}

func (r *AcademicYearRepository) Count(ctx context.Context, tenantID string, filter AcademicYearListFilter) (int, error) {
	query := `SELECT COUNT(*) FROM academic_years WHERE tenant_id = $1`
	args := []any{tenantID}
	argIdx := 2
	applyAcademicYearFilters(&query, &args, &argIdx, filter)

	var total int
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

func (r *AcademicYearRepository) List(ctx context.Context, tenantID string, filter AcademicYearListFilter) ([]AcademicYearRow, error) {
	query := `SELECT id, code, name, starts_on, ends_on, status, created_at FROM academic_years WHERE tenant_id = $1`
	args := []any{tenantID}
	argIdx := 2
	applyAcademicYearFilters(&query, &args, &argIdx, filter)
	query += ` ORDER BY created_at DESC LIMIT $` + strconv.Itoa(argIdx) + ` OFFSET $` + strconv.Itoa(argIdx+1)
	args = append(args, filter.Limit, filter.Offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var years []AcademicYearRow
	for rows.Next() {
		var y AcademicYearRow
		if err := rows.Scan(&y.ID, &y.Code, &y.Name, &y.StartsOn, &y.EndsOn, &y.Status, &y.CreatedAt); err != nil {
			continue
		}
		years = append(years, y)
	}
	return years, nil
}

func (r *AcademicYearRepository) CodeExists(ctx context.Context, tenantID, code string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM academic_years WHERE tenant_id = $1 AND code = $2)`, tenantID, code).Scan(&exists)
	return exists, err
}

func (r *AcademicYearRepository) Exists(ctx context.Context, tenantID, yearID string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM academic_years WHERE id = $1 AND tenant_id = $2)`, yearID, tenantID).Scan(&exists)
	return exists, err
}

func (r *AcademicYearRepository) Create(ctx context.Context, tenantID string, input CreateAcademicYearInput) (CreatedAcademicYear, error) {
	var yearID string
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO academic_years (tenant_id, code, name, starts_on, ends_on, status)
		 VALUES ($1, $2, $3, NULLIF($4,'')::date, NULLIF($5,'')::date, 'active') RETURNING id`,
		tenantID, input.Code, input.Name, input.StartsOn, input.EndsOn,
	).Scan(&yearID)
	if err != nil {
		return CreatedAcademicYear{}, err
	}
	return CreatedAcademicYear{ID: yearID, Code: input.Code, Name: input.Name, Status: "active"}, nil
}

func (r *AcademicYearRepository) UpdateName(ctx context.Context, yearID, name string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE academic_years SET name = $1, updated_at = now() WHERE id = $2`, strings.TrimSpace(name), yearID)
	return err
}

func (r *AcademicYearRepository) UpdateStartsOn(ctx context.Context, yearID, startsOn string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE academic_years SET starts_on = NULLIF($1,'')::date, updated_at = now() WHERE id = $2`, startsOn, yearID)
	return err
}

func (r *AcademicYearRepository) UpdateEndsOn(ctx context.Context, yearID, endsOn string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE academic_years SET ends_on = NULLIF($1,'')::date, updated_at = now() WHERE id = $2`, endsOn, yearID)
	return err
}

func (r *AcademicYearRepository) UpdateStatus(ctx context.Context, yearID, status string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE academic_years SET status = $1, updated_at = now() WHERE id = $2`, status, yearID)
	return err
}

func (r *AcademicYearRepository) Archive(ctx context.Context, yearID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE academic_years SET status = 'archived', updated_at = now() WHERE id = $1`, yearID)
	return err
}

func applyAcademicYearFilters(query *string, args *[]any, argIdx *int, filter AcademicYearListFilter) {
	if filter.Status != "" {
		*query += ` AND status = $` + strconv.Itoa(*argIdx)
		*args = append(*args, filter.Status)
		*argIdx++
	}
}
