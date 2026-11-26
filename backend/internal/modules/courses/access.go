package courses

import (
	"database/sql"
	"net/http"

	collabdomain "morfoschools/backend/internal/domain/collaboration"
)

func (h *Handler) requireCourse(w http.ResponseWriter, r *http.Request, courseID string, action collabdomain.AccessAction) bool {
	return h.deps.RequireCourseAccess != nil && h.deps.RequireCourseAccess(w, r, courseID, action)
}

func (h *Handler) courseIDForModule(w http.ResponseWriter, r *http.Request, tenantID, moduleID string) (string, bool) {
	var id string
	if err := h.deps.DB.QueryRowContext(r.Context(), `SELECT course_id FROM course_modules WHERE id = $1 AND tenant_id = $2`, moduleID, tenantID).Scan(&id); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Course module not found", r)
		return "", false
	}
	return id, true
}

func (h *Handler) courseIDForLesson(w http.ResponseWriter, r *http.Request, tenantID, lessonID string) (string, bool) {
	var id string
	if err := h.deps.DB.QueryRowContext(r.Context(), `
		SELECT m.course_id FROM course_lessons l JOIN course_modules m ON m.id = l.module_id
		WHERE l.id = $1 AND l.tenant_id = $2`, lessonID, tenantID).Scan(&id); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Course lesson not found", r)
		return "", false
	}
	return id, true
}

func (h *Handler) courseIDForResource(w http.ResponseWriter, r *http.Request, tenantID, resourceID string) (string, bool) {
	var id string
	if err := h.deps.DB.QueryRowContext(r.Context(), `
		SELECT course_id FROM course_resources WHERE id = $1 AND tenant_id = $2`, resourceID, tenantID).Scan(&id); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Course resource not found", r)
		return "", false
	}
	return id, true
}

func (h *Handler) courseIDForSubmission(w http.ResponseWriter, r *http.Request, tenantID, submissionID string) (string, bool) {
	var id string
	if err := h.deps.DB.QueryRowContext(r.Context(), `
		SELECT m.course_id
		FROM course_assignment_submissions s
		JOIN course_lessons l ON l.id = s.lesson_id
		JOIN course_modules m ON m.id = l.module_id
		WHERE s.id = $1 AND s.tenant_id = $2`, submissionID, tenantID).Scan(&id); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Course submission not found", r)
		return "", false
	}
	return id, true
}

func (h *Handler) requireDraftCourse(w http.ResponseWriter, r *http.Request, tenantID, courseID string) bool {
	var status string
	if err := h.deps.DB.QueryRowContext(r.Context(), `SELECT status FROM courses WHERE id = $1 AND tenant_id = $2`, courseID, tenantID).Scan(&status); err == sql.ErrNoRows {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Course not found", r)
		return false
	} else if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "course_lookup_failed", "Could not verify course status", r)
		return false
	}
	if status != "draft" {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state", "Published or archived Course structure is locked", r)
		return false
	}
	return true
}
