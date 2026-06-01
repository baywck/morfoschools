package app

import (
	"context"
	"database/sql"
	"net/http"
)

func (a *App) checkTeacherSubjectAccess(ctx context.Context, tenantID, userID, subjectID string) bool {
	if subjectID == "" {
		return true
	}
	var isTeacher bool
	_ = a.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM teachers WHERE user_id = $1 AND tenant_id = $2 AND status = 'active')`,
		userID, tenantID,
	).Scan(&isTeacher)
	if !isTeacher {
		return true
	}
	var allowed bool
	_ = a.db.QueryRowContext(ctx,
		`SELECT EXISTS(
		    SELECT 1 FROM teacher_subjects ts
		      JOIN teachers t ON t.id = ts.teacher_id
		     WHERE t.user_id = $1 AND ts.tenant_id = $2 AND ts.subject_id = $3 AND ts.status = 'active'
		)`,
		userID, tenantID, subjectID,
	).Scan(&allowed)
	return allowed
}

// requireExamSubjectAccess enforces that the caller has permission to author
// for the given subject. Returns true when access is granted. When it
// returns false the response has already been written.
func (a *App) requireExamSubjectAccess(
	w http.ResponseWriter, r *http.Request,
	tenantID string, auth *AuthContext, subjectID string,
) bool {
	if a.checkTeacherSubjectAccess(r.Context(), tenantID, auth.UserID, subjectID) {
		return true
	}
	writeErrorJSON(w, http.StatusForbidden, "forbidden",
		"You can only author exams for subjects assigned to you", r)
	return false
}

// requireExamWriteAccess loads an exam by ID, verifies it belongs to the
// caller's tenant, then runs subject-based RBAC against its subject. This
// is the standard write-side gate for any handler that mutates exam
// state by examID-from-URL (publish, archive, restore, sections, gates).
//
// Returns the loaded subject (may be empty) when access granted; empty
// string + false when denied (response already written).
func (a *App) requireExamWriteAccess(
	w http.ResponseWriter, r *http.Request,
	tenantID string, auth *AuthContext, examID string,
) (subjectID string, ok bool) {
	var sid sql.NullString
	err := a.db.QueryRowContext(r.Context(),
		`SELECT subject_id::text FROM exams WHERE id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&sid)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Exam not found", r)
		return "", false
	}
	if sid.Valid && sid.String != "" {
		if !a.requireExamSubjectAccess(w, r, tenantID, auth, sid.String) {
			return "", false
		}
		return sid.String, true
	}
	return "", true
}

// requireQuestionWriteAccess loads the question, verifies it belongs to the
// caller's tenant, then runs requireExamAccess against the parent exam
// (per ADR-0009 layered access model). Returns the loaded examID for
// downstream use, or empty string when access was denied (response
// already written).
//
// Use this anywhere we mutate a question or its options by ID-from-URL.
func (a *App) requireQuestionWriteAccess(
	w http.ResponseWriter, r *http.Request,
	tenantID string, auth *AuthContext, questionID string,
) (examID string, ok bool) {
	_ = auth // signature retained for callers; access check uses request context
	var examIDOut string
	err := a.db.QueryRowContext(r.Context(), `
		SELECT q.exam_id
		  FROM exam_questions q
		 WHERE q.id = $1 AND q.tenant_id = $2`,
		questionID, tenantID,
	).Scan(&examIDOut)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Question not found", r)
		return "", false
	}
	if !a.requireExamAccess(w, r, examIDOut, ActionWrite) {
		return "", false
	}
	return examIDOut, true
}

// requireOptionWriteAccess loads the option, verifies it belongs to the
// caller's tenant, then defers to requireQuestionWriteAccess for the parent
// question's subject RBAC.
func (a *App) requireOptionWriteAccess(
	w http.ResponseWriter, r *http.Request,
	tenantID string, auth *AuthContext, optionID string,
) (questionID string, ok bool) {
	var qid string
	if err := a.db.QueryRowContext(r.Context(),
		`SELECT question_id FROM exam_question_options WHERE id = $1 AND tenant_id = $2`,
		optionID, tenantID,
	).Scan(&qid); err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Option not found", r)
		return "", false
	}
	if _, ok2 := a.requireQuestionWriteAccess(w, r, tenantID, auth, qid); !ok2 {
		return "", false
	}
	return qid, true
}

// joinComma joins a slice of strings with ", ". Local helper to avoid
// pulling in strings.Join just for clarity at call sites.
func joinComma(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ", "
		}
		out += p
	}
	return out
}
