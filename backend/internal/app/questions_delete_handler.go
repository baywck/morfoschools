package app

import (
	"context"
	"net/http"

	examsmodule "morfoschools/backend/internal/modules/exams"
)

func (a *App) handleDeleteQuestion(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleDeleteQuestion(w, r)
}

// --- Options CRUD ---

// validateOptionsAfterMutation simulates the option set after a CRUD
// mutation and runs validateQuestionPayload to catch invariant breaks.
// E.g. cannot reduce MCQ below 2 options or away from 1 correct option,
// cannot mark both true/false options correct.
//
// `simulated` is the post-mutation option list. The function loads the
// parent question type/content/scoringMode and validates against it.
func (a *App) validateOptionsAfterMutation(
	ctx context.Context, tenantID, questionID string, simulated []questionOption,
) (map[string]string, error) {
	converted := make([]examsmodule.QuestionOption, 0, len(simulated))
	for _, option := range simulated {
		converted = append(converted, examsmodule.QuestionOption{Content: option.Content, IsCorrect: option.IsCorrect, SortOrder: option.SortOrder, PointsWeight: option.PointsWeight})
	}
	return examsmodule.NewHandler(a.examModuleDeps()).ValidateOptionsAfterMutation(ctx, tenantID, questionID, converted)
}
