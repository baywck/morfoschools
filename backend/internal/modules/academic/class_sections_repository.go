package academic

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

type ClassSectionRepository struct {
	db *sql.DB
}

func NewClassSectionRepository(db *sql.DB) *ClassSectionRepository {
	return &ClassSectionRepository{db: db}
}

func (r *ClassSectionRepository) Count(ctx context.Context, tenantID string, filter ClassSectionListFilter) (int, error) {
	query := `SELECT COUNT(*) FROM class_sections WHERE tenant_id = $1`
	args := []any{tenantID}
	argIdx := 2
	if filter.Search != "" {
		query += ` AND (name ILIKE $` + strconv.Itoa(argIdx) + ` OR grade_level ILIKE $` + strconv.Itoa(argIdx) + `)`
		args = append(args, "%"+filter.Search+"%")
		argIdx++
	}
	if filter.Status != "" {
		query += ` AND status = $` + strconv.Itoa(argIdx)
		args = append(args, filter.Status)
	}

	var total int
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

func (r *ClassSectionRepository) List(ctx context.Context, tenantID string, filter ClassSectionListFilter) ([]ClassSectionRow, error) {
	query := `SELECT cs.id, cs.name, cs.grade_level, cs.homeroom_teacher_id, cs.capacity, cs.status, cs.created_at,
		COALESCE(u.display_name, '') as teacher_name
		FROM class_sections cs
		LEFT JOIN teachers t ON t.id = cs.homeroom_teacher_id
		LEFT JOIN users u ON u.id = t.user_id
		WHERE cs.tenant_id = $1`
	args := []any{tenantID}
	argIdx := 2
	if filter.Search != "" {
		query += ` AND (cs.name ILIKE $` + strconv.Itoa(argIdx) + ` OR cs.grade_level ILIKE $` + strconv.Itoa(argIdx) + `)`
		args = append(args, "%"+filter.Search+"%")
		argIdx++
	}
	if filter.Status != "" {
		query += ` AND cs.status = $` + strconv.Itoa(argIdx)
		args = append(args, filter.Status)
		argIdx++
	}

	query += ` ORDER BY cs.grade_level ASC, cs.name ASC LIMIT $` + strconv.Itoa(argIdx) + ` OFFSET $` + strconv.Itoa(argIdx+1)
	args = append(args, filter.Limit, filter.Offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sections []ClassSectionRow
	for rows.Next() {
		var s ClassSectionRow
		if err := rows.Scan(&s.ID, &s.Name, &s.GradeLevel, &s.HomeroomTeacherID, &s.Capacity, &s.Status, &s.CreatedAt, &s.TeacherName); err != nil {
			continue
		}
		sections = append(sections, s)
	}
	return sections, nil
}

func (r *ClassSectionRepository) Exists(ctx context.Context, tenantID, sectionID string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM class_sections WHERE id = $1 AND tenant_id = $2)`, sectionID, tenantID).Scan(&exists)
	return exists, err
}

func (r *ClassSectionRepository) TeacherExists(ctx context.Context, tenantID, teacherID string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM teachers WHERE id = $1 AND tenant_id = $2)`, teacherID, tenantID).Scan(&exists)
	return exists, err
}

func (r *ClassSectionRepository) Create(ctx context.Context, tenantID string, input CreateClassSectionInput) (CreatedClassSection, error) {
	var sectionID string
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO class_sections (tenant_id, academic_year_id, name, grade_level, homeroom_teacher_id, capacity, status)
		 VALUES ($1, $2, $3, $4, $5, $6, 'active') RETURNING id`,
		tenantID, input.AcademicYearID, input.Name, input.GradeLevel, input.HomeroomTeacherID, input.Capacity,
	).Scan(&sectionID)
	if err != nil {
		return CreatedClassSection{}, err
	}
	return CreatedClassSection{ID: sectionID, Name: input.Name, GradeLevel: input.GradeLevel, Status: "active"}, nil
}

func (r *ClassSectionRepository) UpdateName(ctx context.Context, sectionID, name string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE class_sections SET name = $1, updated_at = now() WHERE id = $2`, strings.TrimSpace(name), sectionID)
	return err
}

func (r *ClassSectionRepository) UpdateGradeLevel(ctx context.Context, sectionID, gradeLevel string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE class_sections SET grade_level = $1, updated_at = now() WHERE id = $2`, gradeLevel, sectionID)
	return err
}

func (r *ClassSectionRepository) UpdateHomeroomTeacher(ctx context.Context, sectionID string, teacherID *string) error {
	if teacherID == nil || *teacherID == "" {
		_, err := r.db.ExecContext(ctx, `UPDATE class_sections SET homeroom_teacher_id = NULL, updated_at = now() WHERE id = $1`, sectionID)
		return err
	}
	_, err := r.db.ExecContext(ctx, `UPDATE class_sections SET homeroom_teacher_id = $1, updated_at = now() WHERE id = $2`, *teacherID, sectionID)
	return err
}

func (r *ClassSectionRepository) UpdateCapacity(ctx context.Context, sectionID string, capacity int) error {
	_, err := r.db.ExecContext(ctx, `UPDATE class_sections SET capacity = $1, updated_at = now() WHERE id = $2`, capacity, sectionID)
	return err
}

func (r *ClassSectionRepository) UpdateStatus(ctx context.Context, sectionID, status string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE class_sections SET status = $1, updated_at = now() WHERE id = $2`, status, sectionID)
	return err
}

func (r *ClassSectionRepository) Archive(ctx context.Context, sectionID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE class_sections SET status = 'archived', updated_at = now() WHERE id = $1`, sectionID)
	return err
}
