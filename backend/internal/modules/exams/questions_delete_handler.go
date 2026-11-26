package exams

import (
	"context"
	"database/sql"
	"net/http"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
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
	examID, ok := h.RequireQuestionWriteAccess(w, r, tenantID, auth, qid)
	if !ok {
		return
	}

	// Destructive on a live exam: exam_responses CASCADE on question delete,
	// so published/archived exams reject this outright (covers non-kisi exams
	// that have no blueprint to lock).
	if !h.RequireDraftExam(w, r, tenantID, examID) {
		return
	}

	// ADR-0017: the row IS the kisi-kisi item. Once the exam is published its
	// blueprint locks, and deleting an item would silently rewrite the locked
	// kisi-kisi — same 409 the slot route returns.
	if parent, err := blueprintsmodule.ResolveExamSlotParent(r.Context(), h.deps.DB, qid); err == nil && parent.BlueprintStatus == "locked" {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state",
			"Blueprint is locked (parent exam is published)", r)
		return
	}

	outcome, err := DeleteQuestionContent(r.Context(), h.deps.DB, tenantID, qid)
	if err == sql.ErrNoRows {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Question not found", r)
		return
	}
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "delete_failed", "Could not delete question", r)
		return
	}
	if outcome == DeleteOutcomeContentCleared {
		h.deps.Audit(r, &tenantID, auth.UserID, "questions.content_cleared", "exam_question", qid)
		h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": qid, "status": "content_cleared"})
		return
	}
	h.deps.Audit(r, &tenantID, auth.UserID, "questions.delete", "exam_question", qid)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": qid, "status": "deleted"})
}

// DeleteOutcome reports what deleting a question actually did.
type DeleteOutcome string

const (
	// DeleteOutcomeRowDeleted: the row was a bare content question (no kisi-kisi
	// spec) and is gone.
	DeleteOutcomeRowDeleted DeleteOutcome = "deleted"
	// DeleteOutcomeContentCleared: the row is a kisi-kisi item, so only the
	// question content was removed; the numbered slot survives, empty.
	DeleteOutcomeContentCleared DeleteOutcome = "content_cleared"
)

// DeleteQuestionContent removes a question the way teachers expect under
// ADR-0017's one-row model: deleting the QUESTION must not delete the
// kisi-kisi NUMBER it was written for.
//
//   - Row carries kisi-kisi spec → clear only the content side (content,
//     options, key, explanation, rubric); the row stays as a spec-only slot,
//     keeping its number, points and coverage. Deleting the number itself is a
//     separate, explicit action (kisi-kisi tab / delete_blueprint_slot).
//   - Row carries no spec → nothing to preserve; delete the row.
//
// Returns sql.ErrNoRows when the question doesn't exist in this tenant.
func DeleteQuestionContent(ctx context.Context, db QueryExecer, tenantID, questionID string) (DeleteOutcome, error) {
	var hasSpec bool
	if err := db.QueryRowContext(ctx, `
		SELECT `+blueprintsmodule.HasKisiSpec+`
		  FROM exam_questions q
		 WHERE q.id = $1 AND q.tenant_id = $2`,
		questionID, tenantID,
	).Scan(&hasSpec); err != nil {
		return "", err
	}
	if !hasSpec {
		res, err := DeleteQuestion(ctx, db, tenantID, questionID)
		if err != nil {
			return "", err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return "", sql.ErrNoRows
		}
		return DeleteOutcomeRowDeleted, nil
	}
	// Spec-only shape, identical to a freshly created kisi-kisi row: content=''
	// (never NULL — the column is NOT NULL and the whole codebase reads '' as
	// "belum diisi"). Options go too; correct_count is trigger-maintained.
	if _, err := db.ExecContext(ctx,
		`DELETE FROM exam_question_options WHERE question_id = $1 AND tenant_id = $2`,
		questionID, tenantID,
	); err != nil {
		return "", err
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE exam_questions
		   SET content = '', content_hash = NULL, content_normalized = NULL,
		       explanation = NULL, correct_answer = NULL, rubric = NULL,
		       updated_at = now()
		 WHERE id = $1 AND tenant_id = $2`,
		questionID, tenantID,
	); err != nil {
		return "", err
	}
	return DeleteOutcomeContentCleared, nil
}

// DeleteQuestion removes the whole row (spec + content). Use only when the
// numbered item itself should disappear.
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
