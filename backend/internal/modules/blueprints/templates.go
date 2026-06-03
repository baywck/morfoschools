package blueprints

import (
	"context"
	"strconv"
	"strings"
)

type TemplateListFilter struct {
	Search     string
	Status     string
	Curriculum string
	Type       string
	Limit      int
	Offset     int
}

type UpdateTemplateInput struct {
	TemplateID     string
	TenantID       string
	Title          *string
	Description    *string
	SubjectCode    *string
	GradeOrPhase   *string
	StrictCoverage *bool
}

type CreateTemplateInput struct {
	TenantID       string
	OwnerUserID    string
	Title          string
	Description    string
	CurriculumCode string
	SubjectCode    string
	GradeOrPhase   string
	BlueprintType  string
	StrictCoverage bool
}

type TemplateRow struct {
	ID              string  `json:"id"`
	OwnerUserID     string  `json:"ownerUserId"`
	OwnerName       string  `json:"ownerName"`
	Title           string  `json:"title"`
	Description     *string `json:"description,omitempty"`
	CurriculumID    string  `json:"curriculumId"`
	CurriculumCode  string  `json:"curriculumCode"`
	CurriculumLabel string  `json:"competencyLabel"`
	SubjectCode     *string `json:"subjectCode,omitempty"`
	GradeOrPhase    *string `json:"gradeOrPhase,omitempty"`
	BlueprintType   string  `json:"blueprintType"`
	TotalSlots      int     `json:"totalSlots"`
	TotalPoints     float64 `json:"totalPoints"`
	StrictCoverage  bool    `json:"strictCoverage"`
	Status          string  `json:"status"`
	Version         int     `json:"version"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
	CanAccess       bool    `json:"canAccess"`
}

func TransitionBlueprintTemplate(ctx context.Context, db Execer, tenantID, templateID, to, requiredFrom string) (bool, error) {
	q := `UPDATE blueprint_templates SET status = $1, updated_at = now()
		   WHERE id = $2 AND tenant_id = $3`
	args := []any{to, templateID, tenantID}
	if requiredFrom != "" {
		q += ` AND status = $4`
		args = append(args, requiredFrom)
	}
	res, err := db.ExecContext(ctx, q, args...)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func DeleteBlueprintTemplate(ctx context.Context, db Execer, tenantID, templateID string) (bool, error) {
	res, err := db.ExecContext(ctx, `DELETE FROM blueprint_templates WHERE id = $1 AND tenant_id = $2`, templateID, tenantID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func UpdateBlueprintTemplate(ctx context.Context, db Execer, input UpdateTemplateInput) (bool, error) {
	parts := []string{"updated_at = now()", "version = version + 1"}
	args := []any{}
	idx := 1
	add := func(col string, val any) {
		parts = append(parts, col+" = $"+strconv.Itoa(idx))
		args = append(args, val)
		idx++
	}
	if input.Title != nil {
		add("title", *input.Title)
	}
	if input.Description != nil {
		if *input.Description == "" {
			parts = append(parts, "description = NULL")
		} else {
			add("description", *input.Description)
		}
	}
	if input.SubjectCode != nil {
		if *input.SubjectCode == "" {
			parts = append(parts, "subject_code = NULL")
		} else {
			add("subject_code", *input.SubjectCode)
		}
	}
	if input.GradeOrPhase != nil {
		if *input.GradeOrPhase == "" {
			parts = append(parts, "grade_or_phase = NULL")
		} else {
			add("grade_or_phase", *input.GradeOrPhase)
		}
	}
	if input.StrictCoverage != nil {
		add("strict_coverage", *input.StrictCoverage)
	}
	if len(args) == 0 {
		return false, nil
	}
	q := "UPDATE blueprint_templates SET " + strings.Join(parts, ", ") +
		" WHERE id = $" + strconv.Itoa(idx) + " AND tenant_id = $" + strconv.Itoa(idx+1)
	args = append(args, input.TemplateID, input.TenantID)
	res, err := db.ExecContext(ctx, q, args...)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func CreateBlueprintTemplate(ctx context.Context, db Queryer, input CreateTemplateInput) (string, error) {
	var curriculumID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM curricula WHERE code = $1`, input.CurriculumCode).Scan(&curriculumID); err != nil {
		return "", err
	}
	var id string
	err := db.QueryRowContext(ctx, `
		INSERT INTO blueprint_templates (
		    tenant_id, owner_user_id, title, description,
		    curriculum_id, subject_code, grade_or_phase, blueprint_type,
		    strict_coverage, status, version
		) VALUES ($1, $2, $3, NULLIF($4,''),
		          $5, NULLIF($6,''), NULLIF($7,''), $8,
		          $9, 'draft', 1)
		RETURNING id::text`,
		input.TenantID, input.OwnerUserID, input.Title, input.Description,
		curriculumID, strings.TrimSpace(input.SubjectCode), strings.TrimSpace(input.GradeOrPhase),
		input.BlueprintType, input.StrictCoverage).Scan(&id)
	return id, err
}

func CountBlueprintTemplates(ctx context.Context, db Queryer, tenantID string, filter TemplateListFilter) (int, error) {
	whereClause, args, _ := buildTemplateListWhere(tenantID, filter)
	var total int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM blueprint_templates t JOIN curricula c ON c.id = t.curriculum_id`+whereClause, args...).Scan(&total)
	return total, err
}

func ListBlueprintTemplates(ctx context.Context, db Querier, tenantID string, filter TemplateListFilter) ([]TemplateRow, error) {
	whereClause, args, idx := buildTemplateListWhere(tenantID, filter)
	idx++
	limitArg := "$" + strconv.Itoa(idx)
	idx++
	offsetArg := "$" + strconv.Itoa(idx)
	args = append(args, filter.Limit, filter.Offset)

	rows, err := db.QueryContext(ctx, `
		SELECT t.id::text, t.owner_user_id::text, COALESCE(u.display_name, ''),
		       t.title, t.description,
		       t.curriculum_id::text, c.code, c.competency_label,
		       t.subject_code, t.grade_or_phase,
		       t.blueprint_type, t.total_slots, t.total_points, t.strict_coverage,
		       t.status, t.version,
		       t.created_at::text, t.updated_at::text
		  FROM blueprint_templates t
		  JOIN curricula c ON c.id = t.curriculum_id
		  LEFT JOIN users u ON u.id = t.owner_user_id`+whereClause+
		` ORDER BY t.updated_at DESC LIMIT `+limitArg+` OFFSET `+offsetArg, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TemplateRow{}
	for rows.Next() {
		var t TemplateRow
		if err := rows.Scan(&t.ID, &t.OwnerUserID, &t.OwnerName,
			&t.Title, &t.Description,
			&t.CurriculumID, &t.CurriculumCode, &t.CurriculumLabel,
			&t.SubjectCode, &t.GradeOrPhase,
			&t.BlueprintType, &t.TotalSlots, &t.TotalPoints, &t.StrictCoverage,
			&t.Status, &t.Version,
			&t.CreatedAt, &t.UpdatedAt); err == nil {
			out = append(out, t)
		}
	}
	return out, nil
}

func AccessibleTemplateIDs(ctx context.Context, db Querier, tenantID, userID string, templateIDs []string) (map[string]bool, error) {
	out := make(map[string]bool, len(templateIDs))
	if len(templateIDs) == 0 {
		return out, nil
	}
	rows, err := db.QueryContext(ctx, `
		WITH ids AS (SELECT unnest($3::uuid[]) AS template_id)
		SELECT i.template_id::text
		  FROM ids i
		  JOIN blueprint_templates t ON t.id = i.template_id AND t.tenant_id = $2
		 WHERE t.owner_user_id = $1
		    OR EXISTS (
		        SELECT 1 FROM blueprint_template_collaborators c
		         WHERE c.template_id = t.id AND c.user_id = $1
		    )`, userID, tenantID, pgUUIDArray(templateIDs))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			out[id] = true
		}
	}
	return out, nil
}

func LoadBlueprintTemplate(ctx context.Context, db Queryer, tenantID, templateID string) (TemplateRow, error) {
	var t TemplateRow
	err := db.QueryRowContext(ctx, `
		SELECT t.id::text, t.owner_user_id::text, COALESCE(u.display_name, ''),
		       t.title, t.description,
		       t.curriculum_id::text, c.code, c.competency_label,
		       t.subject_code, t.grade_or_phase,
		       t.blueprint_type, t.total_slots, t.total_points, t.strict_coverage,
		       t.status, t.version,
		       t.created_at::text, t.updated_at::text
		  FROM blueprint_templates t
		  JOIN curricula c ON c.id = t.curriculum_id
		  LEFT JOIN users u ON u.id = t.owner_user_id
		 WHERE t.id = $1 AND t.tenant_id = $2`, templateID, tenantID).Scan(&t.ID, &t.OwnerUserID, &t.OwnerName,
		&t.Title, &t.Description,
		&t.CurriculumID, &t.CurriculumCode, &t.CurriculumLabel,
		&t.SubjectCode, &t.GradeOrPhase,
		&t.BlueprintType, &t.TotalSlots, &t.TotalPoints, &t.StrictCoverage,
		&t.Status, &t.Version,
		&t.CreatedAt, &t.UpdatedAt)
	return t, err
}

func pgUUIDArray(ids []string) string {
	if len(ids) == 0 {
		return "{}"
	}
	escaped := make([]string, len(ids))
	for i, id := range ids {
		escaped[i] = `"` + strings.ReplaceAll(id, `"`, `\"`) + `"`
	}
	return "{" + strings.Join(escaped, ",") + "}"
}

func buildTemplateListWhere(tenantID string, filter TemplateListFilter) (string, []any, int) {
	whereParts := []string{"t.tenant_id = $1"}
	args := []any{tenantID}
	idx := 1
	add := func(clause string, val any) {
		idx++
		whereParts = append(whereParts, strings.Replace(clause, "$$", "$"+strconv.Itoa(idx), 1))
		args = append(args, val)
	}
	if filter.Status != "" {
		add("t.status = $$", filter.Status)
	}
	if filter.Curriculum != "" {
		add("c.code = $$", filter.Curriculum)
	}
	if filter.Type != "" {
		add("t.blueprint_type = $$", filter.Type)
	}
	if filter.Search != "" {
		add("t.title ILIKE $$", "%"+filter.Search+"%")
	}
	return " WHERE " + strings.Join(whereParts, " AND "), args, idx
}
