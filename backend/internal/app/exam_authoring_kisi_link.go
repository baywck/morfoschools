package app

import (
	"context"
	"database/sql"

	examsmodule "morfoschools/backend/internal/modules/exams"
)

type ensureQuestionKisiKisiResult = examsmodule.EnsureQuestionKisiKisiResult

func ensureQuestionKisiKisiLink(ctx context.Context, tx *sql.Tx, tenantID string, policy examAuthoringPolicy, blueprintID string, questionID string, draft map[string]any, position int) (ensureQuestionKisiKisiResult, error) {
	return examsmodule.EnsureQuestionKisiKisiLink(ctx, tx, tenantID, policy, blueprintID, questionID, draft, position)
}

func updateExamBlueprintTotals(ctx context.Context, tx *sql.Tx, blueprintID string) error {
	return examsmodule.UpdateExamBlueprintTotals(ctx, tx, blueprintID)
}
