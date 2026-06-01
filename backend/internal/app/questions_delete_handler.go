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
	var qType, content, scoringMode string
	err := a.db.QueryRowContext(ctx,
		`SELECT question_type, content, scoring_mode FROM exam_questions
		  WHERE id = $1 AND tenant_id = $2`,
		questionID, tenantID,
	).Scan(&qType, &content, &scoringMode)
	if err != nil {
		return nil, err
	}
	return validateQuestionPayload(qType, content, scoringMode, simulated), nil
}
