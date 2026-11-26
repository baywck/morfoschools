package exams

import (
	"context"
	"database/sql"
	"net/http"
)

// TeacherSubjectAllowed reports whether userID may author for subjectID:
// non-teachers (admins) always may; active teachers need an active
// teacher_subjects assignment. Free function so non-Handler callers (AI
// tools) share the exact same policy.
func TeacherSubjectAllowed(ctx context.Context, db Queryer, tenantID, userID, subjectID string) bool {
	if subjectID == "" {
		return true
	}
	var isTeacher bool
	_ = db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM teachers WHERE user_id = $1 AND tenant_id = $2 AND status = 'active')`,
		userID, tenantID,
	).Scan(&isTeacher)
	if !isTeacher {
		return true
	}
	var allowed bool
	_ = db.QueryRowContext(ctx,
		`SELECT EXISTS(
		    SELECT 1 FROM teacher_subjects ts
		      JOIN teachers t ON t.id = ts.teacher_id
		     WHERE t.user_id = $1 AND ts.tenant_id = $2 AND ts.subject_id = $3 AND ts.status = 'active'
		)`,
		userID, tenantID, subjectID,
	).Scan(&allowed)
	return allowed
}

func (h *Handler) CheckTeacherSubjectAccess(ctx context.Context, tenantID, userID, subjectID string) bool {
	return TeacherSubjectAllowed(ctx, h.deps.DB, tenantID, userID, subjectID)
}

func (h *Handler) RequireSubjectAccess(
	w http.ResponseWriter, r *http.Request,
	tenantID string, auth AuthContext, subjectID string,
) bool {
	if h.CheckTeacherSubjectAccess(r.Context(), tenantID, auth.UserID, subjectID) {
		return true
	}
	h.deps.WriteError(w, http.StatusForbidden, "forbidden",
		"You can only author exams for subjects assigned to you", r)
	return false
}

func (h *Handler) RequireExamWriteAccess(
	w http.ResponseWriter, r *http.Request,
	tenantID string, auth AuthContext, examID string,
) (subjectID string, ok bool) {
	var sid sql.NullString
	err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT subject_id::text FROM exams WHERE id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&sid)
	if err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Exam not found", r)
		return "", false
	}
	if sid.Valid && sid.String != "" {
		if !h.RequireSubjectAccess(w, r, tenantID, auth, sid.String) {
			return "", false
		}
		return sid.String, true
	}
	return "", true
}

// RequireExamLifecycleAccess gates lifecycle operations (publish, archive,
// hard delete, restore). The exam OWNER always passes: lifecycle manages an
// exam you already own, it doesn't claim a new subject — and subject
// assignments can lapse after creation, which must never strand an exam its
// author can no longer delete. Non-owners fall through to the subject gate.
func (h *Handler) RequireExamLifecycleAccess(
	w http.ResponseWriter, r *http.Request,
	tenantID string, auth AuthContext, examID string,
) bool {
	var ownerID sql.NullString
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT owner_user_id::text FROM exams WHERE id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&ownerID); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Exam not found", r)
		return false
	}
	if ownerID.Valid && ownerID.String == auth.UserID {
		return true
	}
	_, ok := h.RequireExamWriteAccess(w, r, tenantID, auth, examID)
	return ok
}

// RequireDraftExam writes a 409 and returns false when the exam is not in
// draft. Structure/stimulus mutations (groups, moves, snapshots) are locked
// once the exam is published or archived — matching the snapshot-freeze
// invariant documented in migration 000015 and already enforced on group
// delete.
func (h *Handler) RequireDraftExam(
	w http.ResponseWriter, r *http.Request,
	tenantID, examID string,
) bool {
	var status string
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT status FROM exams WHERE id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&status); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Exam not found", r)
		return false
	}
	if status != "draft" {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state",
			"Exam is not in draft; structure and stimulus edits are locked", r)
		return false
	}
	return true
}

func (h *Handler) RequireQuestionWriteAccess(
	w http.ResponseWriter, r *http.Request,
	tenantID string, auth AuthContext, questionID string,
) (examID string, ok bool) {
	_ = auth // signature retained for callers; access check uses request context
	var examIDOut string
	err := h.deps.DB.QueryRowContext(r.Context(), `
		SELECT q.exam_id
		  FROM exam_questions q
		 WHERE q.id = $1 AND q.tenant_id = $2`,
		questionID, tenantID,
	).Scan(&examIDOut)
	if err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Question not found", r)
		return "", false
	}
	if !h.deps.RequireExamAccess(w, r, examIDOut, ActionWrite) {
		return "", false
	}
	return examIDOut, true
}

func (h *Handler) RequireOptionWriteAccess(
	w http.ResponseWriter, r *http.Request,
	tenantID string, auth AuthContext, optionID string,
) (questionID, examID string, ok bool) {
	var qid string
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT question_id FROM exam_question_options WHERE id = $1 AND tenant_id = $2`,
		optionID, tenantID,
	).Scan(&qid); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Option not found", r)
		return "", "", false
	}
	eid, ok2 := h.RequireQuestionWriteAccess(w, r, tenantID, auth, qid)
	if !ok2 {
		return "", "", false
	}
	return qid, eid, true
}
