package app

import (
	"database/sql"
	"fmt"
	"net/http"
)

func (a *App) handlePublishExam(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}

	auth := AuthFromContext(r.Context())
	if _, ok := a.requireExamWriteAccess(w, r, tenantID, auth, examID); !ok {
		return
	}

	// Publish gate: at least one question must exist.
	var questionCount int
	_ = a.db.QueryRowContext(r.Context(),
		`SELECT COUNT(*) FROM exam_questions WHERE exam_id = $1 AND tenant_id = $2`, examID, tenantID,
	).Scan(&questionCount)
	if questionCount == 0 {
		writeValidationError(w, map[string]string{
			"questions": "Cannot publish an exam with zero questions",
		}, r)
		return
	}

	// Strict-coverage gate (ADR-0012). When the exam has
	// uses_kisi_kisi=true AND a draft blueprint AND strict_coverage=true,
	// every slot must be filled. AKM detection is implicit: AKM blueprints
	// are seeded with strict_coverage=true at clone time, so the test is
	// the same regardless of curriculum. When uses_kisi_kisi=false, the
	// gate is bypassed even if a blueprint is present (downgrade path).
	var usesKisiKisi bool
	_ = a.db.QueryRowContext(r.Context(),
		`SELECT uses_kisi_kisi FROM exams WHERE id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&usesKisiKisi)
	var (
		bpID                        sql.NullString
		bpStrict                    bool
		bpTotalSlots, bpFilledSlots int
	)
	_ = a.db.QueryRowContext(r.Context(), `
		SELECT b.id::text, b.strict_coverage, b.total_slots,
		       (SELECT COUNT(*) FROM exam_blueprint_slots s
		          JOIN exam_questions q ON q.blueprint_slot_id = s.id
		         WHERE s.exam_blueprint_id = b.id) AS filled
		  FROM exam_blueprints b
		 WHERE b.exam_id = $1 AND b.tenant_id = $2 AND b.status = 'draft'`,
		examID, tenantID,
	).Scan(&bpID, &bpStrict, &bpTotalSlots, &bpFilledSlots)
	enforceCoverage := usesKisiKisi && bpID.Valid && bpStrict
	if enforceCoverage && bpFilledSlots < bpTotalSlots {
		writeValidationError(w, map[string]string{
			"coverage": fmt.Sprintf("%d filled of %d slots; strict-coverage blueprint requires 100%%", bpFilledSlots, bpTotalSlots),
		}, r)
		return
	}

	// Atomic publish: flip exam.status and lock the blueprint in one tx.
	// Locking the blueprint mirrors ADR-0010's lifecycle: a published
	// exam's kisi-kisi is read-only and matches what students see.
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "publish_failed", "Could not publish exam", r)
		return
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(r.Context(),
		`UPDATE exams SET status = 'published', published_at = now(), updated_at = now()
		  WHERE id = $1 AND tenant_id = $2 AND status = 'draft'`,
		examID, tenantID,
	)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "publish_failed", "Could not publish exam", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeErrorJSON(w, http.StatusConflict, "invalid_state", "Exam is not in draft status", r)
		return
	}

	if _, err := tx.ExecContext(r.Context(),
		`UPDATE exam_blueprints SET status = 'locked', updated_at = now()
		  WHERE exam_id = $1 AND tenant_id = $2 AND status = 'draft'`,
		examID, tenantID,
	); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "publish_failed", "Could not lock blueprint", r)
		return
	}

	if err := tx.Commit(); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "publish_failed", "Could not finalize publish", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "exams.publish", "exam", examID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": examID, "status": "published"})
}

func (a *App) handleArchiveExam(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	examID := r.PathValue("id")
	// Archive is a destructive lifecycle change — owner / admin only.
	if !a.requireExamAccess(w, r, examID, ActionDelete) {
		return
	}

	auth := AuthFromContext(r.Context())
	if _, ok := a.requireExamWriteAccess(w, r, tenantID, auth, examID); !ok {
		return
	}

	res, err := a.db.ExecContext(r.Context(),
		`UPDATE exams SET status = 'archived', archived_at = now(), updated_at = now()
		  WHERE id = $1 AND tenant_id = $2 AND status != 'archived'`,
		examID, tenantID,
	)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "archive_failed", "Could not archive exam", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Exam not found or already archived", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "exams.archive", "exam", examID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": examID, "status": "archived"})
}

func (a *App) handleHardDeleteExam(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionDelete) {
		return
	}

	auth := AuthFromContext(r.Context())
	if _, ok := a.requireExamWriteAccess(w, r, tenantID, auth, examID); !ok {
		return
	}

	res, err := a.db.ExecContext(r.Context(),
		`DELETE FROM exams WHERE id = $1 AND tenant_id = $2`,
		examID, tenantID,
	)
	if err != nil {
		a.logger.Error("hard delete exam failed", "error", err, "examId", examID)
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed", "Could not permanently delete exam", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Exam not found", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "exams.hard_delete", "exam", examID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": examID, "status": "deleted"})
}

func (a *App) handleRestoreExam(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}

	auth := AuthFromContext(r.Context())
	if _, ok := a.requireExamWriteAccess(w, r, tenantID, auth, examID); !ok {
		return
	}

	res, err := a.db.ExecContext(r.Context(),
		`UPDATE exams SET status = 'draft', archived_at = NULL, updated_at = now()
		  WHERE id = $1 AND tenant_id = $2 AND status = 'archived'`,
		examID, tenantID,
	)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "restore_failed", "Could not restore exam", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Exam not found or not archived", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "exams.restore", "exam", examID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": examID, "status": "draft"})
}

// checkTeacherSubjectAccess is the non-HTTP predicate at the heart of
// exam authoring RBAC. Tenant admins / staff with exams:write but no
// active teacher profile are allowed for any subject. Teachers must have
// an active (tenant, subject) row in teacher_subjects.
//
// Subject "" or NULL is treated as no-subject and always allowed (the
// exam is unscoped). Use this from AI tool executors and any internal
// path; HTTP handlers should prefer requireExamSubjectAccess which writes
// the 403 response.
