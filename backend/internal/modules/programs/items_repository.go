package programs

import "context"

func (r *ProgramRepository) ProgramIDForSection(ctx context.Context, tenantID, sectionID string) (string, error) {
	var programID string
	err := r.db.QueryRowContext(ctx, `SELECT program_id FROM program_sections WHERE id = $1 AND tenant_id = $2`, sectionID, tenantID).Scan(&programID)
	return programID, err
}

func (r *ProgramRepository) NextItemSortOrder(ctx context.Context, sectionID string) (int, error) {
	var maxOrder int
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_order), 0) FROM program_items WHERE section_id = $1`, sectionID).Scan(&maxOrder)
	return maxOrder + 1, err
}

func (r *ProgramRepository) CreateItem(ctx context.Context, tenantID, programID, sectionID string, input CreateProgramItemInput, sortOrder int, isRequired bool, maxAttempts int) (string, error) {
	var itemID string
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO program_items (tenant_id, program_id, section_id, item_type, item_id, sort_order, is_required, passing_grade, max_attempts)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		tenantID, programID, sectionID, input.ItemType, input.ItemID, sortOrder, isRequired, input.PassingGrade, maxAttempts,
	).Scan(&itemID)
	return itemID, err
}

func (r *ProgramRepository) UpdateItem(ctx context.Context, tenantID, itemID string, input UpdateProgramItemInput) error {
	if input.SortOrder != nil {
		if _, err := r.db.ExecContext(ctx, `UPDATE program_items SET sort_order = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, *input.SortOrder, itemID, tenantID); err != nil {
			return err
		}
	}
	if input.IsRequired != nil {
		if _, err := r.db.ExecContext(ctx, `UPDATE program_items SET is_required = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, *input.IsRequired, itemID, tenantID); err != nil {
			return err
		}
	}
	if input.PassingGrade != nil {
		if _, err := r.db.ExecContext(ctx, `UPDATE program_items SET passing_grade = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, *input.PassingGrade, itemID, tenantID); err != nil {
			return err
		}
	}
	if input.MaxAttempts != nil {
		if _, err := r.db.ExecContext(ctx, `UPDATE program_items SET max_attempts = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, *input.MaxAttempts, itemID, tenantID); err != nil {
			return err
		}
	}
	return nil
}

func (r *ProgramRepository) DeleteItem(ctx context.Context, tenantID, itemID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM program_items WHERE id = $1 AND tenant_id = $2`, itemID, tenantID)
	return err
}
