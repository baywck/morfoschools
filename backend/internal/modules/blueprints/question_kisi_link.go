package blueprints

import (
	"context"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
)

type QuestionKisiLinkItem struct {
	CompetencyCode        string
	CompetencyDescription string
	Materi                string
	Indikator             string
	CognitiveLevel        string
	Difficulty            string
	QuestionType          string
	Points                float64
}

func InsertQuestionKisiSlot(ctx context.Context, tx DBTX, blueprintID string, position int, item QuestionKisiLinkItem) (string, error) {
	var slotID string
	err := tx.QueryRowContext(ctx, `
		INSERT INTO exam_blueprint_slots (
		    exam_blueprint_id, position,
		    competency_code, competency_description, materi, indikator,
		    cognitive_level, difficulty, question_type, points,
		    capaian_pembelajaran, elemen_cp, materi_pokok, indikator_soal
		) VALUES ($1,$2,NULLIF($3,''),NULLIF($4,''),NULLIF($5,''),NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),NULLIF($9,''),$10,
		          NULLIF($4,''),NULLIF($3,''),NULLIF($5,''),NULLIF($6,''))
		RETURNING id::text`,
		blueprintID, position, item.CompetencyCode, item.CompetencyDescription, item.Materi, item.Indikator,
		item.CognitiveLevel, item.Difficulty, item.QuestionType, item.Points,
	).Scan(&slotID)
	return slotID, err
}

func LinkQuestionToBlueprintSlot(ctx context.Context, tx Execer, tenantID, questionID, slotID string) error {
	_, err := tx.ExecContext(ctx, `UPDATE exam_questions SET blueprint_slot_id=$1, updated_at=now() WHERE id=$2 AND tenant_id=$3`, slotID, questionID, tenantID)
	return err
}

func RecomputeExamBlueprintTotalsByID(ctx context.Context, tx Execer, blueprintID string) error {
	return RecomputeBlueprintTotals(ctx, tx, "exam_blueprints", "exam_blueprint_slots", "exam_blueprint_id", blueprintID)
}

func ToQuestionKisiLinkItem(item blueprintdomain.AutoKisiItem) QuestionKisiLinkItem {
	return QuestionKisiLinkItem{
		CompetencyCode:        item.CompetencyCode,
		CompetencyDescription: item.CompetencyDescription,
		Materi:                item.Materi,
		Indikator:             item.Indikator,
		CognitiveLevel:        item.CognitiveLevel,
		Difficulty:            item.Difficulty,
		QuestionType:          item.QuestionType,
		Points:                item.Points,
	}
}
