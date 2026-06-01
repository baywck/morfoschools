package exams

import (
	"context"
	"database/sql"
	"net/http"
)

func (h *Handler) CheckTeacherSubjectAccess(ctx context.Context, tenantID, userID, subjectID string) bool {
	if subjectID == "" {
		return true
	}
	var isTeacher bool
	_ = h.deps.DB.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM teachers WHERE user_id = $1 AND tenant_id = $2 AND status = 'active')`,
		userID, tenantID,
	).Scan(&isTeacher)
	if !isTeacher {
		return true
	}
	var allowed bool
	_ = h.deps.DB.QueryRowContext(ctx,
		`SELECT EXISTS(
		    SELECT 1 FROM teacher_subjects ts
		      JOIN teachers t ON t.id = ts.teacher_id
		     WHERE t.user_id = $1 AND ts.tenant_id = $2 AND ts.subject_id = $3 AND ts.status = 'active'
		)`,
		userID, tenantID, subjectID,
	).Scan(&allowed)
	return allowed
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
) (questionID string, ok bool) {
	var qid string
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT question_id FROM exam_question_options WHERE id = $1 AND tenant_id = $2`,
		optionID, tenantID,
	).Scan(&qid); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Option not found", r)
		return "", false
	}
	if _, ok2 := h.RequireQuestionWriteAccess(w, r, tenantID, auth, qid); !ok2 {
		return "", false
	}
	return qid, true
}
