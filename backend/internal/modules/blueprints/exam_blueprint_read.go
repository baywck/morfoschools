package blueprints

import (
	"context"
	"database/sql"
	"strconv"
)

type ExamBlueprintRow struct {
	ID                    string  `json:"id"`
	ExamID                string  `json:"examId"`
	SourceTemplateID      *string `json:"sourceTemplateId,omitempty"`
	SourceTemplateVersion *int    `json:"sourceTemplateVersion,omitempty"`
	CreatedVia            string  `json:"createdVia"`
	Title                 string  `json:"title"`
	Description           *string `json:"description,omitempty"`
	CurriculumCode        string  `json:"curriculumCode"`
	CompetencyLabel       string  `json:"competencyLabel"`
	BlueprintType         string  `json:"blueprintType"`
	TotalSlots            int     `json:"totalSlots"`
	TotalPoints           float64 `json:"totalPoints"`
	StrictCoverage        bool    `json:"strictCoverage"`
	Status                string  `json:"status"`
	FilledSlots           int     `json:"filledSlots"`
	Coverage              float64 `json:"coverage"`
	CreatedAt             string  `json:"createdAt"`
}

func LoadExamBlueprint(ctx context.Context, db Queryer, examID, tenantID string) (ExamBlueprintRow, error) {
	var bp ExamBlueprintRow
	var srcID, srcVer sql.NullString
	err := db.QueryRowContext(ctx, `
		SELECT b.id::text, b.exam_id::text, b.source_template_id::text,
		       b.source_template_version::text, b.created_via,
		       b.title, b.description, c.code, c.competency_label,
		       b.blueprint_type, b.total_slots, b.total_points, b.strict_coverage,
		       b.status, b.created_at::text
		  FROM exam_blueprints b
		  JOIN curricula c ON c.id = b.curriculum_id
		 WHERE b.exam_id = $1 AND b.tenant_id = $2`,
		examID, tenantID,
	).Scan(&bp.ID, &bp.ExamID, &srcID, &srcVer, &bp.CreatedVia,
		&bp.Title, &bp.Description, &bp.CurriculumCode, &bp.CompetencyLabel,
		&bp.BlueprintType, &bp.TotalSlots, &bp.TotalPoints, &bp.StrictCoverage,
		&bp.Status, &bp.CreatedAt)
	if err != nil {
		return bp, err
	}
	if srcID.Valid {
		v := srcID.String
		bp.SourceTemplateID = &v
	}
	if srcVer.Valid {
		if v, err := strconv.Atoi(srcVer.String); err == nil {
			bp.SourceTemplateVersion = &v
		}
	}

	_ = db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM exam_blueprint_slots s
		  JOIN exam_questions q ON q.blueprint_slot_id = s.id
		 WHERE s.exam_blueprint_id = $1`,
		bp.ID,
	).Scan(&bp.FilledSlots)
	if bp.TotalSlots > 0 {
		bp.Coverage = float64(bp.FilledSlots) / float64(bp.TotalSlots)
	}
	return bp, nil
}
