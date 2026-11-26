package exams

import (
	"encoding/json"
	"net/http"
	"strings"
)

// MonitorRow is one student's live state on the proctor screen.
type MonitorRow struct {
	AttemptID      string   `json:"attemptId"`
	StudentID      string   `json:"studentId"`
	StudentName    string   `json:"studentName"`
	ClassName      *string  `json:"className"`
	AttemptNo      int      `json:"attemptNo"`
	Status         string   `json:"status"`
	StartedAt      string   `json:"startedAt"`
	DeadlineAt     *string  `json:"deadlineAt"`
	SubmittedAt    *string  `json:"submittedAt"`
	ViolationCount int      `json:"violationCount"`
	FrozenAt       *string  `json:"frozenAt"`
	Statement      *string  `json:"unlockStatement"`
	AutoSubmitted  bool     `json:"autoSubmitted"`
	Score          *float64 `json:"score"`
	Passed         *bool    `json:"passed"`
	PendingManual  int      `json:"pendingManualCount"`
	AnsweredCount  int      `json:"answeredCount"`
}

// canOverseeExam is the coarse gate for the monitoring screen: tenant admins
// and the exam owner always pass, everyone else needs a duty row.
func (h *Handler) canOverseeExam(r *http.Request, tenantID, examID string) bool {
	auth := h.deps.AuthFromContext(r)
	if h.deps.IsTenantAdmin(auth) {
		return true
	}
	return CanProctor(r.Context(), h.deps.DB, tenantID, auth.UserID, examID, "")
}

// HandleMonitorAttempts lists attempts for the classes this user may oversee.
// Frozen students sort first — they are the ones actively waiting on a human.
func (h *Handler) HandleMonitorAttempts(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	examID := r.PathValue("id")
	if !h.canOverseeExam(r, tenantID, examID) {
		h.deps.WriteError(w, http.StatusForbidden, "forbidden", "Kamu bukan pengawas ujian ini", r)
		return
	}
	auth := h.deps.AuthFromContext(r)
	overseeAll := h.deps.IsTenantAdmin(auth)

	rows, err := h.deps.DB.QueryContext(r.Context(), `
		SELECT a.id::text, st.id::text, COALESCE(u.display_name, u.email), cs.name,
		       a.attempt_no, a.status, a.started_at::text, a.deadline_at::text,
		       a.submitted_at::text, a.violation_count, a.frozen_at::text,
		       a.unlock_statement, a.auto_submitted, a.score, a.passed,
		       COALESCE((SELECT COUNT(*) FROM exam_responses r
		                  JOIN exam_questions q ON q.id = r.question_id
		                 WHERE r.attempt_id = a.id AND q.question_type = 'essay'
		                   AND r.score IS NULL), 0),
		       COALESCE((SELECT COUNT(*) FROM exam_responses r WHERE r.attempt_id = a.id), 0)
		  FROM exam_attempts a
		  JOIN students st ON st.id = a.student_id
		  JOIN users u ON u.id = st.user_id
		  LEFT JOIN class_sections cs ON cs.id = st.class_section_id
		 WHERE a.tenant_id = $1 AND a.exam_id = $2 AND a.status <> 'voided'
		   AND ($4 OR EXISTS (
		        SELECT 1 FROM exam_proctors p
		        JOIN teachers t ON t.id = p.teacher_id
		        WHERE p.exam_id = $2 AND p.tenant_id = $1
		          AND t.user_id = $3 AND t.status = 'active'
		          AND (p.class_section_id IS NULL OR p.class_section_id = st.class_section_id)
		   ) OR EXISTS (
		        SELECT 1 FROM exams e WHERE e.id = $2 AND e.tenant_id = $1 AND e.owner_user_id = $3
		   ))
		 ORDER BY (a.frozen_at IS NOT NULL) DESC, a.frozen_at,
		          (a.status = 'in_progress') DESC, u.display_name`,
		tenantID, examID, auth.UserID, overseeAll)
	if err != nil {
		h.deps.Logger.Error("monitor attempts failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "monitor_failed", "Tidak bisa memuat daftar peserta", r)
		return
	}
	defer rows.Close()

	out := []MonitorRow{}
	for rows.Next() {
		var m MonitorRow
		if err := rows.Scan(&m.AttemptID, &m.StudentID, &m.StudentName, &m.ClassName,
			&m.AttemptNo, &m.Status, &m.StartedAt, &m.DeadlineAt, &m.SubmittedAt,
			&m.ViolationCount, &m.FrozenAt, &m.Statement, &m.AutoSubmitted,
			&m.Score, &m.Passed, &m.PendingManual, &m.AnsweredCount); err != nil {
			h.deps.Logger.Error("scan monitor row failed", "error", err)
			continue
		}
		out = append(out, m)
	}
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"attempts": out})
}

// HandleUnlockAttempt releases a frozen attempt.
//
// The deadline is pushed forward by exactly how long the attempt sat frozen,
// so the student neither loses the time they spent waiting nor gains free
// time by triggering a freeze. The proctor's note is recorded as an integrity
// event — the berita acara for why the release was granted.
func (h *Handler) HandleUnlockAttempt(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}
	attemptID := r.PathValue("attemptId")

	var examID, classSectionID string
	var frozen bool
	if err := h.deps.DB.QueryRowContext(r.Context(), `
		SELECT a.exam_id::text, COALESCE(st.class_section_id::text, ''), a.frozen_at IS NOT NULL
		  FROM exam_attempts a JOIN students st ON st.id = a.student_id
		 WHERE a.id = $1 AND a.tenant_id = $2`, attemptID, tenantID,
	).Scan(&examID, &classSectionID, &frozen); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Sesi ujian tidak ditemukan", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	// Narrowed to the student's own class: duty over 10-A must not unlock 10-B.
	if !h.deps.IsTenantAdmin(auth) && !CanProctor(r.Context(), h.deps.DB, tenantID, auth.UserID, examID, classSectionID) {
		h.deps.WriteError(w, http.StatusForbidden, "forbidden", "Kamu bukan pengawas kelas siswa ini", r)
		return
	}
	if !frozen {
		h.deps.WriteError(w, http.StatusConflict, "not_frozen", "Sesi ujian ini tidak sedang terkunci", r)
		return
	}

	var req struct {
		Note string `json:"note"`
	}
	_ = h.readJSON(r, &req)

	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "unlock_failed", "Tidak bisa membuka sesi ujian", r)
		return
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(r.Context(), `
		UPDATE exam_attempts
		   SET deadline_at = CASE WHEN deadline_at IS NULL THEN NULL
		                          ELSE deadline_at + (now() - frozen_at) END,
		       frozen_at = NULL,
		       violation_count = 0,
		       unlock_statement = NULL
		 WHERE id = $1 AND frozen_at IS NOT NULL`, attemptID); err != nil {
		h.deps.Logger.Error("unlock attempt failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "unlock_failed", "Tidak bisa membuka sesi ujian", r)
		return
	}
	meta, _ := json.Marshal(map[string]string{"note": strings.TrimSpace(req.Note), "by": auth.UserID})
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO exam_integrity_events (tenant_id, attempt_id, event_type, metadata)
		VALUES ($1, $2, 'unlocked', $3::jsonb)`, tenantID, attemptID, string(meta)); err != nil {
		h.deps.Logger.Error("record unlock event failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "unlock_failed", "Tidak bisa mencatat berita acara", r)
		return
	}
	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "unlock_failed", "Tidak bisa membuka sesi ujian", r)
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "exams.attempt.unlock", "exam_attempt", attemptID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "unlocked"})
}

// HandleAttemptIntegrityLog returns the recorded events for one attempt so a
// proctor can see what actually happened before deciding to release.
func (h *Handler) HandleAttemptIntegrityLog(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	attemptID := r.PathValue("attemptId")
	var examID string
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT exam_id::text FROM exam_attempts WHERE id = $1 AND tenant_id = $2`,
		attemptID, tenantID).Scan(&examID); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Sesi ujian tidak ditemukan", r)
		return
	}
	if !h.canOverseeExam(r, tenantID, examID) {
		h.deps.WriteError(w, http.StatusForbidden, "forbidden", "Kamu bukan pengawas ujian ini", r)
		return
	}
	rows, err := h.deps.DB.QueryContext(r.Context(), `
		SELECT event_type, COALESCE(metadata->>'note', metadata->>'detail', ''), created_at::text
		  FROM exam_integrity_events
		 WHERE attempt_id = $1 AND tenant_id = $2
		 ORDER BY created_at DESC LIMIT 100`, attemptID, tenantID)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "log_failed", "Tidak bisa memuat catatan", r)
		return
	}
	defer rows.Close()
	type event struct {
		Type      string `json:"type"`
		Detail    string `json:"detail"`
		CreatedAt string `json:"createdAt"`
	}
	out := []event{}
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.Type, &e.Detail, &e.CreatedAt); err != nil {
			continue
		}
		out = append(out, e)
	}
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"events": out})
}
