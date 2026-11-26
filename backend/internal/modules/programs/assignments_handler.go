package programs

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
)

// Assignments are access GRANTS, not enrollments. A teacher predefines who
// may access the program (specific students, classes, or everyone) even while
// the program is still draft; grants only take effect for students once the
// program is published. Enrollment rows are materialized lazily, one student
// at a time, on the student's own first visit (syncStudentEnrollments in the
// courses module) — never in bulk here.

type AssignmentRow struct {
	ID            string  `json:"id"`
	TargetType    string  `json:"targetType"`
	TargetID      *string `json:"targetId"`
	TargetName    string  `json:"targetName"`
	Status        string  `json:"status"`
	AssignedAt    string  `json:"assignedAt"`
	StartsAt      *string `json:"startsAt"`
	TargetCount   int     `json:"targetCount"`
	EnrolledCount int     `json:"enrolledCount"`
}

func (h *Handler) handleListProgramAssignments(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	programID := r.PathValue("id")
	if _, ok := h.requireProgramAccess(w, r, tenantID, programID); !ok {
		return
	}

	rows, err := h.deps.DB.QueryContext(r.Context(), `
		SELECT a.id, a.target_type, a.target_id, a.status, a.assigned_at::text, a.starts_at::text,
		       CASE a.target_type
		           WHEN 'all_students' THEN 'Semua siswa'
		           WHEN 'class_section' THEN COALESCE(cs.name, '(kelas terhapus)')
		           ELSE COALESCE(u.display_name, '(siswa terhapus)')
		       END,
		       CASE a.target_type
		           WHEN 'all_students' THEN (SELECT COUNT(*) FROM students st WHERE st.tenant_id = a.tenant_id AND st.status = 'active')
		           WHEN 'class_section' THEN (SELECT COUNT(*) FROM students st WHERE st.tenant_id = a.tenant_id AND st.class_section_id = a.target_id AND st.status = 'active')
		           ELSE 1
		       END,
		       (SELECT COUNT(*) FROM program_enrollment_sources src WHERE src.assignment_id = a.id)
		FROM program_assignments a
		LEFT JOIN class_sections cs ON a.target_type = 'class_section' AND cs.id = a.target_id
		LEFT JOIN students s ON a.target_type = 'student' AND s.id = a.target_id
		LEFT JOIN users u ON u.id = s.user_id
		WHERE a.tenant_id = $1 AND a.program_id = $2
		ORDER BY a.assigned_at DESC`, tenantID, programID)
	if err != nil {
		h.deps.Logger.Error("list program assignments failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "assignments_lookup_failed", "Could not load assignments", r)
		return
	}
	defer rows.Close()
	out := []AssignmentRow{}
	for rows.Next() {
		var a AssignmentRow
		if err := rows.Scan(&a.ID, &a.TargetType, &a.TargetID, &a.Status, &a.AssignedAt, &a.StartsAt, &a.TargetName, &a.TargetCount, &a.EnrolledCount); err != nil {
			h.deps.WriteError(w, http.StatusInternalServerError, "assignments_lookup_failed", "Could not load assignments", r)
			return
		}
		out = append(out, a)
	}
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"assignments": out})
}

func (h *Handler) handleCreateProgramAssignment(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" || !h.deps.RequireCSRF(w, r) {
		return
	}
	programID := r.PathValue("id")
	p, ok := h.requireProgramAccess(w, r, tenantID, programID)
	if !ok {
		return
	}
	if p.Status == "archived" {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state", "Archived program cannot accept new access", r)
		return
	}

	var req struct {
		TargetType string   `json:"targetType"`
		TargetID   *string  `json:"targetId"`
		TargetIDs  []string `json:"targetIds"`
		StartsAt   *string  `json:"startsAt"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if req.TargetType != "class_section" && req.TargetType != "student" && req.TargetType != "all_students" {
		h.deps.WriteValidation(w, map[string]string{"targetType": "targetType must be class_section, student, or all_students"}, r)
		return
	}
	var startsAt *time.Time
	if req.StartsAt != nil && strings.TrimSpace(*req.StartsAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(*req.StartsAt))
		if err != nil {
			h.deps.WriteValidation(w, map[string]string{"startsAt": "Waktu mulai tidak valid"}, r)
			return
		}
		startsAt = &t
	}
	targets := []string{}
	seen := map[string]bool{}
	if req.TargetID != nil {
		req.TargetIDs = append(req.TargetIDs, *req.TargetID)
	}
	for _, t := range req.TargetIDs {
		t = strings.TrimSpace(t)
		if t != "" && !seen[t] {
			seen[t] = true
			targets = append(targets, t)
		}
	}
	if req.TargetType == "all_students" {
		targets = []string{""}
	} else if len(targets) == 0 {
		h.deps.WriteValidation(w, map[string]string{"targetIds": "Pilih minimal satu target"}, r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	ids, skipped, err := createAssignments(r.Context(), h.deps.DB, tenantID, programID, req.TargetType, targets, auth.UserID, startsAt)
	if errors.Is(err, sql.ErrNoRows) {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Program or target not found", r)
		return
	}
	if err != nil {
		if strings.Contains(err.Error(), "invalid input syntax") {
			h.deps.WriteValidation(w, map[string]string{"targetIds": "Target tidak valid"}, r)
			return
		}
		if strings.Contains(err.Error(), "idx_program_assignments_active_") {
			h.deps.WriteValidation(w, map[string]string{"targetIds": "Target sudah punya akses aktif"}, r)
			return
		}
		h.deps.Logger.Error("create program assignment failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create assignment", r)
		return
	}
	for _, id := range ids {
		h.deps.Audit(r, &tenantID, auth.UserID, "programs.assign", "program_assignment", id)
	}
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"ids": ids, "skipped": skipped})
}

// handleUpdateProgramAssignment reschedules an active grant. startsAt null or
// absent opens the grant immediately ("open now").
func (h *Handler) handleUpdateProgramAssignment(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" || !h.deps.RequireCSRF(w, r) {
		return
	}
	assignmentID := r.PathValue("assignmentId")
	var programID string
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT program_id FROM program_assignments WHERE id = $1 AND tenant_id = $2`, assignmentID, tenantID,
	).Scan(&programID); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Assignment not found", r)
		return
	}
	if _, ok := h.requireProgramAccess(w, r, tenantID, programID); !ok {
		return
	}

	var req struct {
		StartsAt *string `json:"startsAt"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	var startsAt *time.Time
	if req.StartsAt != nil && strings.TrimSpace(*req.StartsAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(*req.StartsAt))
		if err != nil {
			h.deps.WriteValidation(w, map[string]string{"startsAt": "Waktu mulai tidak valid"}, r)
			return
		}
		startsAt = &t
	}

	res, err := h.deps.DB.ExecContext(r.Context(), `
		UPDATE program_assignments SET starts_at = $3
		WHERE id = $1 AND tenant_id = $2 AND status = 'active'`, assignmentID, tenantID, startsAt)
	if err != nil {
		h.deps.Logger.Error("update program assignment failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update assignment", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state", "Assignment is no longer active", r)
		return
	}
	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.assignment_reschedule", "program_assignment", assignmentID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": assignmentID, "status": "updated"})
}

// handleOpenAllProgramAssignments clears every future schedule on the
// program's active grants in one statement — "open everything now".
func (h *Handler) handleOpenAllProgramAssignments(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" || !h.deps.RequireCSRF(w, r) {
		return
	}
	programID := r.PathValue("id")
	if _, ok := h.requireProgramAccess(w, r, tenantID, programID); !ok {
		return
	}
	res, err := h.deps.DB.ExecContext(r.Context(), `
		UPDATE program_assignments SET starts_at = NULL
		WHERE tenant_id = $1 AND program_id = $2 AND status = 'active'
		  AND starts_at IS NOT NULL AND starts_at > now()`, tenantID, programID)
	if err != nil {
		h.deps.Logger.Error("open all program assignments failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not open assignments", r)
		return
	}
	opened, _ := res.RowsAffected()
	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.assignments_open_now", "program", programID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"opened": opened})
}

func (h *Handler) handleDeleteProgramAssignment(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" || !h.deps.RequireCSRF(w, r) {
		return
	}
	assignmentID := r.PathValue("assignmentId")
	var programID string
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT program_id FROM program_assignments WHERE id = $1 AND tenant_id = $2`, assignmentID, tenantID,
	).Scan(&programID); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Assignment not found", r)
		return
	}
	if _, ok := h.requireProgramAccess(w, r, tenantID, programID); !ok {
		return
	}

	if err := endAssignment(r.Context(), h.deps.DB, tenantID, assignmentID); errors.Is(err, sql.ErrNoRows) {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Assignment not found", r)
		return
	} else if err != nil {
		h.deps.Logger.Error("end program assignment failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "delete_failed", "Could not end assignment", r)
		return
	}
	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.unassign", "program_assignment", assignmentID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": assignmentID, "status": "ended"})
}

// createAssignments inserts access grants only — no enrollment writes, so
// granting "all students" in a school of thousands stays O(1). Targets that
// already hold an active grant are skipped, making the call idempotent.
func createAssignments(ctx context.Context, db *sql.DB, tenantID, programID, targetType string, targetIDs []string, assignedBy string, startsAt *time.Time) ([]string, int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()

	// Re-check status inside the tx: archive may have raced the access gate.
	var one int
	if err := tx.QueryRowContext(ctx,
		`SELECT 1 FROM programs WHERE id = $1 AND tenant_id = $2 AND status <> 'archived'`, programID, tenantID,
	).Scan(&one); err != nil {
		return nil, 0, err
	}

	created := []string{}
	skipped := 0
	for _, targetID := range targetIDs {
		if targetType != "all_students" {
			table := "class_sections"
			if targetType == "student" {
				table = "students"
			}
			if err := tx.QueryRowContext(ctx, "SELECT 1 FROM "+table+" WHERE id = $1 AND tenant_id = $2", targetID, tenantID).Scan(&one); err != nil {
				return nil, 0, err
			}
		}
		var exists bool
		if targetType == "all_students" {
			err = tx.QueryRowContext(ctx, `
				SELECT EXISTS(SELECT 1 FROM program_assignments
				WHERE tenant_id = $1 AND program_id = $2 AND target_type = 'all_students' AND status = 'active')`,
				tenantID, programID).Scan(&exists)
		} else {
			err = tx.QueryRowContext(ctx, `
				SELECT EXISTS(SELECT 1 FROM program_assignments
				WHERE tenant_id = $1 AND program_id = $2 AND target_type = $3 AND target_id = $4 AND status = 'active')`,
				tenantID, programID, targetType, targetID).Scan(&exists)
		}
		if err != nil {
			return nil, 0, err
		}
		if exists {
			skipped++
			continue
		}
		var assignmentID string
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO program_assignments (tenant_id, program_id, target_type, target_id, assigned_by, starts_at)
			VALUES ($1, $2, $3, NULLIF($4, '')::uuid, $5, $6)
			RETURNING id`, tenantID, programID, targetType, targetID, assignedBy, startsAt).Scan(&assignmentID); err != nil {
			return nil, 0, err
		}
		created = append(created, assignmentID)
	}
	return created, skipped, tx.Commit()
}

func endAssignment(ctx context.Context, db *sql.DB, tenantID, assignmentID string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE program_assignments SET status = 'ended', ends_at = now()
		WHERE id = $1 AND tenant_id = $2 AND status <> 'ended'`, assignmentID, tenantID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	rows, err := tx.QueryContext(ctx,
		`DELETE FROM program_enrollment_sources WHERE tenant_id = $1 AND assignment_id = $2 RETURNING enrollment_id`,
		tenantID, assignmentID)
	if err != nil {
		return err
	}
	var enrollmentIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		enrollmentIDs = append(enrollmentIDs, id)
	}
	rows.Close()
	for _, id := range enrollmentIDs {
		if _, err := tx.ExecContext(ctx, `
			UPDATE program_enrollments e SET status = 'withdrawn', withdrawn_at = now()
			WHERE e.id = $1 AND e.status = 'active'
			  AND NOT EXISTS (SELECT 1 FROM program_enrollment_sources s WHERE s.enrollment_id = e.id)`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
