package programs

import (
	"context"
	"strings"
)

func (r *ProgramRepository) ListSections(ctx context.Context, tenantID, programID string) ([]ProgramSectionRow, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT ps.id, ps.title, ps.sort_order, ps.unlock_mode, ps.is_required,
		 (SELECT json_agg(json_build_object('id', pi.id, 'itemType', pi.item_type, 'itemId', pi.item_id, 'sortOrder', pi.sort_order, 'isRequired', pi.is_required, 'passingGrade', pi.passing_grade, 'maxAttempts', pi.max_attempts) ORDER BY pi.sort_order)
		  FROM program_items pi WHERE pi.section_id = ps.id) as items
		 FROM program_sections ps
		 WHERE ps.program_id = $1 AND ps.tenant_id = $2
		 ORDER BY ps.sort_order`,
		programID, tenantID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sections []ProgramSectionRow
	for rows.Next() {
		var s ProgramSectionRow
		if err := rows.Scan(&s.ID, &s.Title, &s.SortOrder, &s.UnlockMode, &s.IsRequired, &s.ItemsJSON); err != nil {
			continue
		}
		sections = append(sections, s)
	}
	return sections, nil
}

func (r *ProgramRepository) NextSectionSortOrder(ctx context.Context, programID string) (int, error) {
	var maxOrder int
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_order), 0) FROM program_sections WHERE program_id = $1`, programID).Scan(&maxOrder)
	return maxOrder + 1, err
}

func (r *ProgramRepository) CreateSection(ctx context.Context, tenantID, programID string, input CreateProgramSectionInput, sortOrder int, isRequired bool) (string, error) {
	var sectionID string
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO program_sections (tenant_id, program_id, title, sort_order, unlock_mode, is_required)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		tenantID, programID, input.Title, sortOrder, input.UnlockMode, isRequired,
	).Scan(&sectionID)
	return sectionID, err
}

func (r *ProgramRepository) UpdateSection(ctx context.Context, tenantID, sectionID string, input UpdateProgramSectionInput) error {
	if input.Title != nil {
		if _, err := r.db.ExecContext(ctx, `UPDATE program_sections SET title = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, strings.TrimSpace(*input.Title), sectionID, tenantID); err != nil {
			return err
		}
	}
	if input.SortOrder != nil {
		if _, err := r.db.ExecContext(ctx, `UPDATE program_sections SET sort_order = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, *input.SortOrder, sectionID, tenantID); err != nil {
			return err
		}
	}
	if input.UnlockMode != nil {
		if _, err := r.db.ExecContext(ctx, `UPDATE program_sections SET unlock_mode = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, *input.UnlockMode, sectionID, tenantID); err != nil {
			return err
		}
	}
	if input.IsRequired != nil {
		if _, err := r.db.ExecContext(ctx, `UPDATE program_sections SET is_required = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, *input.IsRequired, sectionID, tenantID); err != nil {
			return err
		}
	}
	return nil
}

func (r *ProgramRepository) DeleteSection(ctx context.Context, tenantID, sectionID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM program_sections WHERE id = $1 AND tenant_id = $2`, sectionID, tenantID)
	return err
}
