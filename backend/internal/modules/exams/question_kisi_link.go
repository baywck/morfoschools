package exams

import (
	"context"
	"database/sql"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	questiondomain "morfoschools/backend/internal/domain/questions"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

type EnsureQuestionKisiKisiResult struct {
	SlotID  string
	Created bool
}

func EnsureQuestionKisiKisiLink(ctx context.Context, tx *sql.Tx, tenantID string, policy questiondomain.AuthoringPolicy, blueprintID string, questionID string, draft map[string]any, position int) (EnsureQuestionKisiKisiResult, error) {
	if !policy.UsesKisiKisi || blueprintID == "" || QuestionHasBlueprintSlot(ctx, tx, questionID) {
		return EnsureQuestionKisiKisiResult{}, nil
	}
	item := blueprintdomain.KisiItemFromQuestionMap(questionID, draft, position)
	if blueprintdomain.HasKOMPPrefix(item.CompetencyCode) {
		item.CompetencyCode = InferNextCompetencyCode(ctx, tx, blueprintID, position)
	}
	slotID, err := blueprintsmodule.InsertQuestionKisiSlot(ctx, tx, blueprintID, position, blueprintsmodule.QuestionKisiLinkItem{
		CompetencyCode:        item.CompetencyCode,
		CompetencyDescription: item.CompetencyDescription,
		Materi:                item.Materi,
		Indikator:             item.Indikator,
		CognitiveLevel:        item.CognitiveLevel,
		Difficulty:            item.Difficulty,
		QuestionType:          item.QuestionType,
		Points:                item.Points,
	})
	if err != nil {
		return EnsureQuestionKisiKisiResult{}, err
	}
	if err := blueprintsmodule.LinkQuestionToBlueprintSlot(ctx, tx, tenantID, questionID, slotID); err != nil {
		return EnsureQuestionKisiKisiResult{}, err
	}
	MarkExamAIContextStale(ctx, tx, tenantID, policy.ExamID)
	return EnsureQuestionKisiKisiResult{SlotID: slotID, Created: true}, nil
}

func UpdateExamBlueprintTotals(ctx context.Context, tx *sql.Tx, blueprintID string) error {
	return blueprintsmodule.RecomputeExamBlueprintTotalsByID(ctx, tx, blueprintID)
}
