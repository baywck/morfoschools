package courses

import (
	"io"
	"net/http"
	"strings"
	"time"

	"morfoschools/backend/internal/platform/storage"
)

// docProxyClient streams lesson documents from R2 to the in-portal reader.
var docProxyClient = &http.Client{Timeout: 120 * time.Second}

// handleLessonDocument streams a reachable document lesson's file through
// the backend so the in-portal PDF reader (pdf.js) can fetch it same-origin
// — the public assets domain sends no CORS headers. Only files under our own
// assets base are proxied; arbitrary teacher-pasted URLs are refused so this
// can never be used as an open proxy.
func (h *Handler) handleLessonDocument(w http.ResponseWriter, r *http.Request) {
	tenantID, studentID := h.requireStudent(w, r)
	if tenantID == "" {
		return
	}
	lessonID := r.PathValue("lessonId")
	contentType, _, err := lessonReachable(r.Context(), h.deps.DB, tenantID, studentID, lessonID)
	if err != nil {
		h.deps.Logger.Error("lesson reachability failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "lesson_lookup_failed", "Could not load lesson", r)
		return
	}
	if contentType != "document" {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Lesson not found", r)
		return
	}
	var url string
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT COALESCE(content_url, '') FROM course_lessons WHERE id = $1 AND tenant_id = $2`,
		lessonID, tenantID).Scan(&url); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Lesson not found", r)
		return
	}
	base := strings.TrimRight(h.deps.AssetsBaseURL, "/")
	if base == "" || !strings.HasPrefix(url, base+"/") {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Document is not hosted on the assets storage", r)
		return
	}
	resp, err := docProxyClient.Get(url)
	if err != nil {
		h.deps.WriteError(w, http.StatusBadGateway, "fetch_failed", "Could not fetch document", r)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		h.deps.WriteError(w, http.StatusBadGateway, "fetch_failed", "Could not fetch document", r)
		return
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		w.Header().Set("Content-Length", cl)
	}
	w.Header().Set("Cache-Control", "private, max-age=300")
	_, _ = io.Copy(w, resp.Body)
}

// requireStudent resolves the caller's student profile after the usual
// permission/tenant preamble. Returns ("", "") when a response was written.
func (h *Handler) requireStudent(w http.ResponseWriter, r *http.Request) (tenantID, studentID string) {
	if !h.deps.RequirePermission(w, r, "courses:read") {
		return "", ""
	}
	tenantID = h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return "", ""
	}
	auth := h.deps.AuthFromContext(r)
	studentID, err := StudentIDForUser(r.Context(), h.deps.DB, tenantID, auth.UserID)
	if err != nil {
		h.deps.Logger.Error("resolve student failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "student_lookup_failed", "Could not resolve student profile", r)
		return "", ""
	}
	if studentID == "" {
		h.deps.WriteError(w, http.StatusForbidden, "not_a_student", "Only students can access this resource", r)
		return "", ""
	}
	return tenantID, studentID
}

func (h *Handler) handleMyCourses(w http.ResponseWriter, r *http.Request) {
	tenantID, studentID := h.requireStudent(w, r)
	if tenantID == "" {
		return
	}
	if err := SyncStudentEnrollments(r.Context(), h.deps.DB, tenantID, studentID); err != nil {
		h.deps.Logger.Error("sync enrollments failed", "error", err)
		// Non-fatal: stale enrollments still render.
	}
	courses, err := listMyCourses(r.Context(), h.deps.DB, tenantID, studentID)
	if err != nil {
		h.deps.Logger.Error("list my courses failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "courses_lookup_failed", "Could not load courses", r)
		return
	}
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"courses": courses})
}

func (h *Handler) handleMyCourseDetail(w http.ResponseWriter, r *http.Request) {
	tenantID, studentID := h.requireStudent(w, r)
	if tenantID == "" {
		return
	}
	courseID := r.PathValue("id")
	ok, err := courseReachable(r.Context(), h.deps.DB, tenantID, studentID, courseID)
	if err != nil {
		h.deps.Logger.Error("course reachability failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "courses_lookup_failed", "Could not load course", r)
		return
	}
	if !ok {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Course not found", r)
		return
	}
	detail, err := loadCourseDetail(r.Context(), h.deps.DB, tenantID, courseID)
	if err != nil {
		h.deps.Logger.Error("load course detail failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "courses_lookup_failed", "Could not load course", r)
		return
	}
	progress, submissions, err := loadStudentCourseState(r.Context(), h.deps.DB, tenantID, studentID, courseID)
	if err != nil {
		h.deps.Logger.Error("load student course state failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "courses_lookup_failed", "Could not load course", r)
		return
	}
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{
		"course":      detail,
		"progress":    progress,
		"submissions": submissions,
	})
}

func (h *Handler) handleCompleteLesson(w http.ResponseWriter, r *http.Request) {
	tenantID, studentID := h.requireStudent(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}
	lessonID := r.PathValue("lessonId")
	contentType, courseID, err := lessonReachable(r.Context(), h.deps.DB, tenantID, studentID, lessonID)
	if err != nil {
		h.deps.Logger.Error("lesson reachability failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "complete_failed", "Could not complete lesson", r)
		return
	}
	if contentType == "" {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Lesson not found", r)
		return
	}
	if contentType == "assignment" {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state", "Assignment lessons are completed through teacher approval", r)
		return
	}
	// ponytail: timer/video_end gates are client-enforced; the server trusts
	// this call. Upgrade path: server-side view-time tracking.
	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "complete_failed", "Could not complete lesson", r)
		return
	}
	defer tx.Rollback()
	if err := completeLessonAndProject(r.Context(), tx, tenantID, studentID, courseID, lessonID); err != nil {
		h.deps.Logger.Error("complete lesson failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "complete_failed", "Could not complete lesson", r)
		return
	}
	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "complete_failed", "Could not complete lesson", r)
		return
	}
	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "courses.lesson_complete", "course_lesson", lessonID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"lessonId": lessonID, "completed": true})
}

func (h *Handler) handleSubmitAssignment(w http.ResponseWriter, r *http.Request) {
	tenantID, studentID := h.requireStudent(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}
	if h.deps.UploadObject == nil {
		h.deps.WriteError(w, http.StatusServiceUnavailable, "storage_unavailable", "File storage is not configured", r)
		return
	}
	lessonID := r.PathValue("lessonId")
	contentType, _, err := lessonReachable(r.Context(), h.deps.DB, tenantID, studentID, lessonID)
	if err != nil {
		h.deps.Logger.Error("lesson reachability failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "submit_failed", "Could not submit assignment", r)
		return
	}
	if contentType == "" {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Lesson not found", r)
		return
	}
	if contentType != "assignment" {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state", "This lesson does not accept submissions", r)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxSubmissionUploadBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		h.deps.WriteError(w, http.StatusRequestEntityTooLarge, "file_too_large", "File exceeds the 20MB limit", r)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		h.deps.WriteValidation(w, map[string]string{"file": "File is required"}, r)
		return
	}
	defer file.Close()
	fileType := header.Header.Get("Content-Type")
	if !storage.AllowedSubmissionContentType(fileType) {
		h.deps.WriteValidation(w, map[string]string{"file": "File type is not allowed"}, r)
		return
	}

	url, err := h.deps.UploadObject(r.Context(),
		storage.SubmissionObjectKey(lessonID, studentID, header.Filename),
		fileType, "public, max-age=31536000, immutable", file)
	if err != nil {
		h.deps.Logger.Error("submission upload failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "submit_failed", "Could not upload file", r)
		return
	}

	id, err := insertSubmission(r.Context(), h.deps.DB, tenantID, lessonID, studentID,
		url, header.Filename, header.Size, fileType, r.FormValue("note"))
	if err != nil {
		if strings.Contains(err.Error(), "idx_cas_one_pending") {
			h.deps.WriteValidation(w, map[string]string{"file": "Sudah ada pengumpulan yang menunggu review"}, r)
			return
		}
		h.deps.Logger.Error("insert submission failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "submit_failed", "Could not save submission", r)
		return
	}
	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "courses.submission_create", "course_submission", id)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": id, "status": "submitted"})
}
