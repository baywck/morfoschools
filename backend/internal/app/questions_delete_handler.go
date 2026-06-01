package app

import (
	"context"
	"net/http"
)

func (a *App) handleDeleteQuestion(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	qid := r.PathValue("questionId")

	auth := AuthFromContext(r.Context())
	if _, ok := a.requireQuestionWriteAccess(w, r, tenantID, auth, qid); !ok {
		return
	}

	res, err := a.db.ExecContext(r.Context(),
		`DELETE FROM exam_questions WHERE id = $1 AND tenant_id = $2`,
		qid, tenantID,
	)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed", "Could not delete question", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Question not found", r)
		return
	}
	a.audit(r.Context(), &tenantID, auth.UserID, "questions.delete", "exam_question", qid, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": qid, "status": "deleted"})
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
