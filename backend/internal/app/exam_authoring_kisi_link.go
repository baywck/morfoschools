package app

import (
	"context"
	"database/sql"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	examsmodule "morfoschools/backend/internal/modules/exams"
)

type ensureQuestionKisiKisiResult struct {
	SlotID  string
	Created bool
}

func ensureQuestionKisiKisiLink(ctx context.Context, tx *sql.Tx, tenantID string, policy examAuthoringPolicy, blueprintID string, questionID string, draft map[string]any, position int) (ensureQuestionKisiKisiResult, error) {
	if !policy.UsesKisiKisi || blueprintID == "" || examsmodule.QuestionHasBlueprintSlot(ctx, tx, questionID) {
		return ensureQuestionKisiKisiResult{}, nil
	}
	item := blueprintdomain.KisiItemFromQuestionMap(questionID, draft, position)
	if blueprintdomain.HasKOMPPrefix(item.CompetencyCode) {
		item.CompetencyCode = inferNextCompetencyCodeTx(ctx, tx, blueprintID, position)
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
		return ensureQuestionKisiKisiResult{}, err
	}
	if err := blueprintsmodule.LinkQuestionToBlueprintSlot(ctx, tx, tenantID, questionID, slotID); err != nil {
		return ensureQuestionKisiKisiResult{}, err
	}
	examsmodule.MarkExamAIContextStale(ctx, tx, tenantID, policy.ExamID)
	return ensureQuestionKisiKisiResult{SlotID: slotID, Created: true}, nil
}

func updateExamBlueprintTotals(ctx context.Context, tx *sql.Tx, blueprintID string) error {
	return blueprintsmodule.RecomputeExamBlueprintTotalsByID(ctx, tx, blueprintID)
}
