package courses

import (
	"database/sql"
	"errors"
	"net/http"

	collabdomain "morfoschools/backend/internal/domain/collaboration"
)

type TeacherSubmissionRow struct {
	ID          string  `json:"id"`
	LessonID    string  `json:"lessonId"`
	LessonTitle string  `json:"lessonTitle"`
	StudentName string  `json:"studentName"`
	FileURL     string  `json:"fileUrl"`
	FileName    string  `json:"fileName"`
	Note        *string `json:"note"`
	Status      string  `json:"status"`
	ReviewNote  *string `json:"reviewNote"`
	SubmittedAt string  `json:"submittedAt"`
}

func (h *Handler) handleListCourseSubmissions(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "courses:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	courseID := r.PathValue("id")
	if !h.requireCourse(w, r, courseID, collabdomain.ActionWrite) {
		return
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "submitted"
	}
	switch status {
	case "submitted", "approved", "rejected", "all":
	default:
		h.deps.WriteValidation(w, map[string]string{"status": "Invalid status filter"}, r)
		return
	}

	rows, err := h.deps.DB.QueryContext(r.Context(), `
		SELECT cas.id, cas.lesson_id, l.title, COALESCE(u.display_name, '(siswa terhapus)'),
		       cas.file_url, cas.file_name, cas.note, cas.status, cas.review_note, cas.submitted_at::text
		FROM course_assignment_submissions cas
		JOIN course_lessons l ON l.id = cas.lesson_id
		JOIN course_modules m ON m.id = l.module_id
		LEFT JOIN students s ON s.id = cas.student_id
		LEFT JOIN users u ON u.id = s.user_id
		WHERE cas.tenant_id = $1 AND m.course_id = $2
		  AND ($3 = 'all' OR cas.status = $3)
		ORDER BY cas.submitted_at DESC`,
		tenantID, courseID, status)
	if err != nil {
		h.deps.Logger.Error("list submissions failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "submissions_lookup_failed", "Could not load submissions", r)
		return
	}
	defer rows.Close()
	out := []TeacherSubmissionRow{}
	for rows.Next() {
		var s TeacherSubmissionRow
		if err := rows.Scan(&s.ID, &s.LessonID, &s.LessonTitle, &s.StudentName, &s.FileURL, &s.FileName,
			&s.Note, &s.Status, &s.ReviewNote, &s.SubmittedAt); err != nil {
			h.deps.WriteError(w, http.StatusInternalServerError, "submissions_lookup_failed", "Could not load submissions", r)
			return
		}
		out = append(out, s)
	}
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"submissions": out})
}

func (h *Handler) handleReviewSubmission(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := h.requireWriteAccess(w, r)
	if tenantID == "" {
		return
	}
	submissionID := r.PathValue("id")
	courseID, ok := h.courseIDForSubmission(w, r, tenantID, submissionID)
	if !ok || !h.requireCourse(w, r, courseID, collabdomain.ActionWrite) {
		return
	}
	var req struct {
		Status     string `json:"status"`
		ReviewNote string `json:"reviewNote"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if req.Status != "approved" && req.Status != "rejected" {
		h.deps.WriteValidation(w, map[string]string{"status": "status must be approved or rejected"}, r)
		return
	}

	// One tx: flip the submission, and on approve mark the lesson complete
	// for that student so progress can never miss an approval.
	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "review_failed", "Could not review submission", r)
		return
	}
	defer tx.Rollback()

	var lessonID, studentID string
	err = tx.QueryRowContext(r.Context(), `
		UPDATE course_assignment_submissions cas
		SET status = $1, review_note = NULLIF($2, ''), reviewed_by = $3, reviewed_at = now()
		FROM course_lessons l
		JOIN course_modules m ON m.id = l.module_id
		WHERE cas.id = $4 AND cas.tenant_id = $5 AND cas.status = 'submitted'
		  AND l.id = cas.lesson_id
		RETURNING cas.lesson_id, cas.student_id, m.course_id`,
		req.Status, req.ReviewNote, userID, submissionID, tenantID,
	).Scan(&lessonID, &studentID, &courseID)
	if errors.Is(err, sql.ErrNoRows) {
		// Not found, other tenant, or already reviewed.
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "No pending submission to review", r)
		return
	}
	if err != nil {
		h.deps.Logger.Error("review submission failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "review_failed", "Could not review submission", r)
		return
	}

	if req.Status == "approved" {
		if err := completeLessonAndProject(r.Context(), tx, tenantID, studentID, courseID, lessonID); err != nil {
			h.deps.Logger.Error("complete lesson on approve failed", "error", err)
			h.deps.WriteError(w, http.StatusInternalServerError, "review_failed", "Could not review submission", r)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "review_failed", "Could not review submission", r)
		return
	}
	h.deps.Audit(r, &tenantID, userID, "courses.submission_review", "course_submission", submissionID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": submissionID, "status": req.Status})
}
