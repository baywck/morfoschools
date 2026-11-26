package programs

import (
	"context"
	"strings"
)

func (r *ProgramRepository) ListSections(ctx context.Context, tenantID, programID string) ([]ProgramSectionRow, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT ps.id, ps.title, ps.sort_order, ps.unlock_mode
		FROM program_sections ps
		WHERE ps.program_id = $1 AND ps.tenant_id = $2
		ORDER BY ps.sort_order, ps.id`, programID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sections := []ProgramSectionRow{}
	sectionIdx := map[string]int{}
	for rows.Next() {
		var s ProgramSectionRow
		if err := rows.Scan(&s.ID, &s.Title, &s.SortOrder, &s.UnlockMode); err != nil {
			return nil, err
		}
		s.Items = []ProgramItemRow{}
		sectionIdx[s.ID] = len(sections)
		sections = append(sections, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	itemRows, err := r.db.QueryContext(ctx, `
		SELECT pi.id, pi.section_id, pi.item_type, pi.item_id,
		       COALESCE(c.title, e.title, '(item terhapus)') AS title,
		       COALESCE(c.status, e.status, 'missing') AS status,
		       pi.sort_order, pi.is_required
		FROM program_items pi
		LEFT JOIN courses c ON pi.item_type = 'course' AND c.id = pi.item_id AND c.tenant_id = pi.tenant_id
		LEFT JOIN exams e ON pi.item_type = 'exam' AND e.id = pi.item_id AND e.tenant_id = pi.tenant_id
		WHERE pi.program_id = $1 AND pi.tenant_id = $2
		ORDER BY pi.sort_order, pi.id`, programID, tenantID)
	if err != nil {
		return nil, err
	}
	defer itemRows.Close()
	for itemRows.Next() {
		var sectionID string
		var item ProgramItemRow
		if err := itemRows.Scan(&item.ID, &sectionID, &item.ItemType, &item.ItemID, &item.Title, &item.Status,
			&item.SortOrder, &item.IsRequired); err != nil {
			return nil, err
		}
		if idx, ok := sectionIdx[sectionID]; ok {
			sections[idx].Items = append(sections[idx].Items, item)
		}
	}
	return sections, itemRows.Err()
}

func (r *ProgramRepository) NextSectionSortOrder(ctx context.Context, programID string) (int, error) {
	var maxOrder int
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_order), -1) FROM program_sections WHERE program_id = $1`, programID).Scan(&maxOrder)
	return maxOrder + 1, err
}

func (r *ProgramRepository) CreateSection(ctx context.Context, tenantID, programID string, input CreateProgramSectionInput, sortOrder int) (string, error) {
	var sectionID string
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO program_sections (tenant_id, program_id, title, sort_order, unlock_mode)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		tenantID, programID, input.Title, sortOrder, input.UnlockMode).Scan(&sectionID)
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
	return nil
}

func (r *ProgramRepository) DeleteSection(ctx context.Context, tenantID, sectionID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM program_sections WHERE id = $1 AND tenant_id = $2`, sectionID, tenantID)
	return err
}
