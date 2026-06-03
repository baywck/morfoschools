package exams

import (
	"context"
	"database/sql"
	"net/http"
)

func (h *Handler) HandleDeleteQuestion(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}
	qid := r.PathValue("questionId")

	auth := h.deps.AuthFromContext(r)
	if _, ok := h.RequireQuestionWriteAccess(w, r, tenantID, auth, qid); !ok {
		return
	}

	res, err := DeleteQuestion(r.Context(), h.deps.DB, tenantID, qid)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "delete_failed", "Could not delete question", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Question not found", r)
		return
	}
	h.deps.Audit(r, &tenantID, auth.UserID, "questions.delete", "exam_question", qid)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": qid, "status": "deleted"})
}

// ValidateOptionsAfterMutation simulates the option set after a CRUD mutation
// and runs domain question payload validation to catch invariant breaks.
func DeleteQuestion(ctx context.Context, db Execer, tenantID, questionID string) (sql.Result, error) {
	return db.ExecContext(ctx, `DELETE FROM exam_questions WHERE id = $1 AND tenant_id = $2`, questionID, tenantID)
}

func (h *Handler) ValidateOptionsAfterMutation(ctx context.Context, tenantID, questionID string, simulated []QuestionOption) (map[string]string, error) {
	var qType, content, scoringMode string
	err := h.deps.DB.QueryRowContext(ctx,
		`SELECT question_type, content, scoring_mode FROM exam_questions
		  WHERE id = $1 AND tenant_id = $2`,
		questionID, tenantID,
	).Scan(&qType, &content, &scoringMode)
	if err != nil {
		return nil, err
	}
	return validateQuestionPayload(qType, content, scoringMode, simulated), nil
}
