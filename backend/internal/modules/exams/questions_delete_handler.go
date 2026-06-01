package exams

import "net/http"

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

	res, err := h.deps.DB.ExecContext(r.Context(),
		`DELETE FROM exam_questions WHERE id = $1 AND tenant_id = $2`,
		qid, tenantID,
	)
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
