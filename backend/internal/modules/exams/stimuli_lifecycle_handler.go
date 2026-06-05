package exams

import "net/http"

// handleSyncStimulusSnapshot copies the current library title + content
// into the stimulus_title_snapshot / stimulus_body_snapshot columns of
// every exam_question_group referencing this stimulus. Allowed only
// when ALL linked exams are status='draft' AND have zero attempts —
// once any exam is published or attempted, the snapshot is frozen.
func (h *Handler) handleSyncStimulusSnapshot(w http.ResponseWriter, r *http.Request) {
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
	id := r.PathValue("id")
	auth := h.deps.AuthFromContext(r)
	if !h.requireStimulusEditAccess(w, r, tenantID, auth, id) {
		return
	}

	// Verify all linked groups belong to draft exams with zero attempts.
	var nonDraft, attempted int
	_ = h.deps.DB.QueryRowContext(r.Context(), `
		SELECT COALESCE(SUM(CASE WHEN e.status != 'draft' THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN EXISTS(
		           SELECT 1 FROM exam_attempts a WHERE a.exam_id = e.id
		       ) THEN 1 ELSE 0 END), 0)
		  FROM exam_question_groups g
		  JOIN exams e ON e.id = g.exam_id
		 WHERE g.stimulus_id = $1 AND g.tenant_id = $2`,
		id, tenantID,
	).Scan(&nonDraft, &attempted)
	if nonDraft > 0 || attempted > 0 {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state",
			"Sync requires every linked exam to be draft with zero attempts. Cannot refresh frozen snapshots.", r)
		return
	}

	res, err := h.deps.DB.ExecContext(r.Context(), `
		UPDATE exam_question_groups g SET
		    stimulus_title_snapshot = s.title,
		    stimulus_body_snapshot  = s.content,
		    updated_at = now()
		  FROM stimuli s
		 WHERE g.stimulus_id = s.id
		   AND s.id = $1 AND s.tenant_id = $2 AND g.tenant_id = $2`,
		id, tenantID,
	)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "sync_failed",
			"Could not sync stimulus snapshots", r)
		return
	}
	count, _ := res.RowsAffected()
	h.deps.Audit(r, &tenantID, auth.UserID, "stimuli.sync_snapshot", "stimulus", id)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{
		"id":            id,
		"status":        "synced",
		"groupsUpdated": count,
	})
}

func (h *Handler) handleArchiveStimulus(w http.ResponseWriter, r *http.Request) {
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
	id := r.PathValue("id")
	auth := h.deps.AuthFromContext(r)
	if !h.requireStimulusEditAccess(w, r, tenantID, auth, id) {
		return
	}

	if _, err := h.deps.DB.ExecContext(r.Context(),
		`UPDATE stimuli SET lifecycle = 'archived', updated_at = now()
		  WHERE id = $1 AND tenant_id = $2 AND lifecycle != 'archived'`,
		id, tenantID,
	); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed",
			"Could not archive stimulus", r)
		return
	}
	h.deps.Audit(r, &tenantID, auth.UserID, "stimuli.archive", "stimulus", id)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": "archived"})
}

// handlePromoteStimulus moves an exam_scoped stimulus into the
// tenant-wide library (lifecycle = shared, parent_exam_id cleared).
// Useful when a stimulus created inline turns out to be reusable.
func (h *Handler) handlePromoteStimulus(w http.ResponseWriter, r *http.Request) {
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
	id := r.PathValue("id")
	auth := h.deps.AuthFromContext(r)
	if !h.requireStimulusEditAccess(w, r, tenantID, auth, id) {
		return
	}

	res, err := h.deps.DB.ExecContext(r.Context(), `
		UPDATE stimuli SET lifecycle = 'shared', parent_exam_id = NULL, updated_at = now()
		 WHERE id = $1 AND tenant_id = $2 AND lifecycle = 'exam_scoped'`,
		id, tenantID,
	)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "promote_failed",
			"Could not promote stimulus", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state",
			"Stimulus is not exam_scoped", r)
		return
	}
	h.deps.Audit(r, &tenantID, auth.UserID, "stimuli.promote", "stimulus", id)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": "shared"})
}

// requireStimulusEditAccess checks owner-or-admin for stimulus mutations.
// Stimuli have no collaborator table (per ADR), so the rule is simpler
// than the exam/course/blueprint helpers.
func (h *Handler) requireStimulusEditAccess(
	w http.ResponseWriter, r *http.Request,
	tenantID string, auth AuthContext, stimulusID string,
) bool {
	if h.deps.IsTenantAdmin(auth) {
		// Confirm existence in tenant
		var exists bool
		_ = h.deps.DB.QueryRowContext(r.Context(),
			`SELECT EXISTS(SELECT 1 FROM stimuli WHERE id = $1 AND tenant_id = $2)`,
			stimulusID, tenantID,
		).Scan(&exists)
		if !exists {
			h.deps.WriteError(w, http.StatusNotFound, "not_found", "Stimulus not found", r)
			return false
		}
		return true
	}

	var ownerID string
	err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT owner_user_id::text FROM stimuli WHERE id = $1 AND tenant_id = $2`,
		stimulusID, tenantID,
	).Scan(&ownerID)
	if err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Stimulus not found", r)
		return false
	}
	if ownerID != auth.UserID {
		h.deps.WriteError(w, http.StatusForbidden, "forbidden",
			"Only the owner or a tenant admin can edit this stimulus", r)
		return false
	}
	return true
}
