package exams

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// joinItemNumbers renders 1-based item numbers as "3, 7, 12".
func joinItemNumbers(nums []int) string {
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ", ")
}

func (h *Handler) HandlePublishExam(w http.ResponseWriter, r *http.Request) {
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
	examID := r.PathValue("id")
	if !h.deps.RequireExamAccess(w, r, examID, ActionWrite) {
		return
	}

	auth := h.deps.AuthFromContext(r)
	if !h.RequireExamLifecycleAccess(w, r, tenantID, auth, examID) {
		return
	}

	// ADR-0017 publish gate. A kisi-kisi item and its question are one row, so
	// completeness is computed per row, not against a separate slot table:
	//   - BLOCK when any item lacks publishable content (reuses ValidatePayload
	//     structural rules), listing the offending item numbers.
	//   - WARN (non-blocking) when a uses_kisi_kisi exam still has items with an
	//     incomplete kisi-kisi spec — surfaced in the success response, never a
	//     hard block.
	// One scan covers the zero-question gate too (completeness.Total).
	completeness, err := LoadExamCompleteness(r.Context(), h.deps.DB, tenantID, examID)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "publish_failed", "Could not verify exam completeness", r)
		return
	}
	if completeness.Total == 0 {
		h.deps.WriteValidation(w, map[string]string{
			"questions": "Cannot publish an exam with zero questions",
		}, r)
		return
	}
	if len(completeness.IncompleteContent) > 0 {
		h.deps.WriteValidation(w, map[string]string{
			"questions": fmt.Sprintf("Soal nomor %s belum lengkap", joinItemNumbers(completeness.IncompleteContent)),
		}, r)
		return
	}

	var usesKisiKisi bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT uses_kisi_kisi FROM exams WHERE id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&usesKisiKisi)
	warnings := map[string]any{}
	if usesKisiKisi && len(completeness.IncompleteSpec) > 0 {
		warnings["kisiKisi"] = fmt.Sprintf(
			"Kisi-kisi nomor %s belum lengkap (boleh publish, sebaiknya dilengkapi)",
			joinItemNumbers(completeness.IncompleteSpec),
		)
	}

	// Atomic publish: flip exam.status and lock the blueprint in one tx.
	// Locking the blueprint mirrors ADR-0010's lifecycle: a published
	// exam's kisi-kisi is read-only and matches what students see.
	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "publish_failed", "Could not publish exam", r)
		return
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(r.Context(),
		`UPDATE exams SET status = 'published', published_at = now(), updated_at = now()
		  WHERE id = $1 AND tenant_id = $2 AND status = 'draft'`,
		examID, tenantID,
	)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "publish_failed", "Could not publish exam", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state", "Exam is not in draft status", r)
		return
	}

	if _, err := tx.ExecContext(r.Context(),
		`UPDATE exam_blueprints SET status = 'locked', updated_at = now()
		  WHERE exam_id = $1 AND tenant_id = $2 AND status = 'draft'`,
		examID, tenantID,
	); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "publish_failed", "Could not lock blueprint", r)
		return
	}

	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "publish_failed", "Could not finalize publish", r)
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "exams.publish", "exam", examID)
	resp := map[string]any{"id": examID, "status": "published"}
	if len(warnings) > 0 {
		resp["warnings"] = warnings
	}
	h.deps.WriteJSON(w, http.StatusOK, resp)
}

// HandleUnpublishExam returns a published exam to draft so the blueprint and
// questions can be edited again.
//
// Allowed even while a published program references it: a draft item is not
// reachable, so students stop seeing the exam, it stops gating sequential
// sections, and it stops holding enrollments open (ItemIsLiveCondition).
// Attempts already under way are unaffected — the attempt handlers key on
// attempt id + student and read the paper snapshot, never the live exam
// status, so a student mid-exam can still save and submit.
//
// Unlike archive this is reversible, hence no requireExamNotInPublishedProgram.
func (h *Handler) HandleUnpublishExam(w http.ResponseWriter, r *http.Request) {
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
	examID := r.PathValue("id")
	if !h.deps.RequireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	auth := h.deps.AuthFromContext(r)
	if !h.RequireExamLifecycleAccess(w, r, tenantID, auth, examID) {
		return
	}

	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "unpublish_failed", "Could not unpublish exam", r)
		return
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(r.Context(),
		`UPDATE exams SET status = 'draft', published_at = NULL, updated_at = now()
		  WHERE id = $1 AND tenant_id = $2 AND status = 'published'`,
		examID, tenantID,
	)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "unpublish_failed", "Could not unpublish exam", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state", "Exam is not published", r)
		return
	}

	// Mirror the publish side, which locks the blueprint. The stored status
	// has to be reset too: the effective status reads as locked whenever the
	// exam is not draft, but falls back to the stored value once it is, so
	// leaving 'locked' here would keep the kisi-kisi read-only.
	if _, err := tx.ExecContext(r.Context(),
		`UPDATE exam_blueprints SET status = 'draft', updated_at = now()
		  WHERE exam_id = $1 AND tenant_id = $2 AND status = 'locked'`,
		examID, tenantID,
	); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "unpublish_failed", "Could not unlock blueprint", r)
		return
	}

	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "unpublish_failed", "Could not finalize unpublish", r)
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "exams.unpublish", "exam", examID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": examID, "status": "draft"})
}

// requireExamNotInPublishedProgram blocks lifecycle transitions that would
// leave a published Program with a dangling item. One definition for both
// archive and hard delete so they can never drift apart.
func (h *Handler) requireExamNotInPublishedProgram(w http.ResponseWriter, r *http.Request, tenantID, examID, errCode, errMsg string) bool {
	var inProgram bool
	if err := h.deps.DB.QueryRowContext(r.Context(), `
		SELECT EXISTS(
			SELECT 1 FROM program_items pi
			JOIN programs p ON p.id = pi.program_id AND p.status = 'published'
			WHERE pi.tenant_id = $2 AND pi.item_type = 'exam' AND pi.item_id = $1)`,
		examID, tenantID).Scan(&inProgram); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, errCode, errMsg, r)
		return false
	}
	if inProgram {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state", "Exam is part of a published program; archive the program first", r)
		return false
	}
	return true
}

func (h *Handler) HandleArchiveExam(w http.ResponseWriter, r *http.Request) {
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
	examID := r.PathValue("id")
	// Archive is a destructive lifecycle change — owner / admin only.
	if !h.deps.RequireExamAccess(w, r, examID, ActionDelete) {
		return
	}

	auth := h.deps.AuthFromContext(r)
	if !h.RequireExamLifecycleAccess(w, r, tenantID, auth, examID) {
		return
	}

	if !h.requireExamNotInPublishedProgram(w, r, tenantID, examID, "archive_failed", "Could not archive exam") {
		return
	}

	res, err := h.deps.DB.ExecContext(r.Context(),
		`UPDATE exams SET status = 'archived', archived_at = now(), updated_at = now()
		  WHERE id = $1 AND tenant_id = $2 AND status != 'archived'`,
		examID, tenantID,
	)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive exam", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Exam not found or already archived", r)
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "exams.archive", "exam", examID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": examID, "status": "archived"})
}

func (h *Handler) HandleHardDeleteExam(w http.ResponseWriter, r *http.Request) {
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
	examID := r.PathValue("id")
	if !h.deps.RequireExamAccess(w, r, examID, ActionDelete) {
		return
	}

	auth := h.deps.AuthFromContext(r)
	if !h.RequireExamLifecycleAccess(w, r, tenantID, auth, examID) {
		return
	}

	// Same gate as archive — hard delete must not bypass it and leave a
	// published program with a dangling required item.
	if !h.requireExamNotInPublishedProgram(w, r, tenantID, examID, "delete_failed", "Could not permanently delete exam") {
		return
	}

	res, err := h.deps.DB.ExecContext(r.Context(),
		`DELETE FROM exams WHERE id = $1 AND tenant_id = $2`,
		examID, tenantID,
	)
	if err != nil {
		h.deps.Logger.Error("hard delete exam failed", "error", err, "examId", examID)
		h.deps.WriteError(w, http.StatusInternalServerError, "delete_failed", "Could not permanently delete exam", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Exam not found", r)
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "exams.hard_delete", "exam", examID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": examID, "status": "deleted"})
}

func (h *Handler) HandleRestoreExam(w http.ResponseWriter, r *http.Request) {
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
	examID := r.PathValue("id")
	if !h.deps.RequireExamAccess(w, r, examID, ActionWrite) {
		return
	}

	auth := h.deps.AuthFromContext(r)
	if !h.RequireExamLifecycleAccess(w, r, tenantID, auth, examID) {
		return
	}

	res, err := h.deps.DB.ExecContext(r.Context(),
		`UPDATE exams SET status = 'draft', archived_at = NULL, updated_at = now()
		  WHERE id = $1 AND tenant_id = $2 AND status = 'archived'`,
		examID, tenantID,
	)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore exam", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Exam not found or not archived", r)
		return
	}

	// Restore returns the exam to authoring. Without this, an exam that was
	// published before being archived keeps its blueprint 'locked' forever —
	// a draft exam whose kisi-kisi can never be edited again.
	if _, err := h.deps.DB.ExecContext(r.Context(),
		`UPDATE exam_blueprints SET status = 'draft', updated_at = now()
		  WHERE exam_id = $1 AND tenant_id = $2 AND status = 'locked'`,
		examID, tenantID,
	); err != nil {
		h.deps.Logger.Error("unlock blueprint on restore failed", "error", err, "examId", examID)
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "exams.restore", "exam", examID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": examID, "status": "draft"})
}
