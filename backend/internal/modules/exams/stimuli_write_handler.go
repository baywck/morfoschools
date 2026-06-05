package exams

import (
	"context"
	"net/http"
	"strconv"
	"strings"
)

func (h *Handler) handleCreateStimulus(w http.ResponseWriter, r *http.Request) {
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

	var req struct {
		Title        string  `json:"title"`
		Content      string  `json:"content"`
		Source       string  `json:"source"`
		Lifecycle    string  `json:"lifecycle"`    // "exam_scoped" | "shared"
		ParentExamID *string `json:"parentExamId"` // required when lifecycle=exam_scoped
	}
	if err := h.deps.ReadJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	req.Content = strings.TrimSpace(req.Content)
	req.Lifecycle = strings.TrimSpace(req.Lifecycle)

	fields := map[string]string{}
	if req.Title == "" {
		fields["title"] = "Title is required"
	}
	if req.Content == "" {
		fields["content"] = "Content is required"
	}
	if req.Lifecycle == "" {
		req.Lifecycle = "exam_scoped"
	}
	if req.Lifecycle != "exam_scoped" && req.Lifecycle != "shared" {
		fields["lifecycle"] = "lifecycle must be 'exam_scoped' or 'shared'"
	}
	if req.Lifecycle == "exam_scoped" && (req.ParentExamID == nil || *req.ParentExamID == "") {
		fields["parentExamId"] = "parentExamId is required for exam_scoped stimuli"
	}
	if len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}

	// If exam_scoped, verify the caller can write to the parent exam.
	if req.Lifecycle == "exam_scoped" && req.ParentExamID != nil {
		if !h.deps.RequireExamAccess(w, r, *req.ParentExamID, ActionWrite) {
			return
		}
	}

	auth := h.deps.AuthFromContext(r)
	parent := ""
	if req.ParentExamID != nil {
		parent = *req.ParentExamID
	}

	var id string
	err := h.deps.DB.QueryRowContext(r.Context(), `
		INSERT INTO stimuli (
		    tenant_id, owner_user_id, type, title, content, source,
		    lifecycle, parent_exam_id
		) VALUES ($1, $2, 'text', $3, $4, NULLIF($5,''),
		          $6, NULLIF($7,'')::uuid)
		RETURNING id::text`,
		tenantID, auth.UserID, req.Title, req.Content, strings.TrimSpace(req.Source),
		req.Lifecycle, parent,
	).Scan(&id)
	if err != nil {
		h.deps.Logger.Error("create stimulus failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed",
			"Could not create stimulus", r)
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "stimuli.create", "stimulus", id)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": id, "lifecycle": req.Lifecycle})
}

func (h *Handler) handleUpdateStimulus(w http.ResponseWriter, r *http.Request) {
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

	var req struct {
		Title   *string `json:"title"`
		Content *string `json:"content"`
		Source  *string `json:"source"`
	}
	if err := h.deps.ReadJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}

	// Lifecycle lock: title/content edits are blocked when any linked
	// exam_question_group sits inside a published exam or an exam that
	// already has at least one attempt. Per Phase 9.5 lifecycle rules,
	// frozen content stays frozen — edits would silently desync the
	// library from what students saw / will see. Source-only edits
	// (citation) are always allowed because the snapshot does not store
	// it.
	if req.Title != nil || req.Content != nil {
		if locked, msg := h.stimulusContentLocked(r.Context(), id, tenantID); locked {
			h.deps.WriteError(w, http.StatusConflict, "invalid_state", msg, r)
			return
		}
	}

	parts := []string{"updated_at = now()"}
	args := []any{}
	idx := 1
	add := func(col string, val any) {
		parts = append(parts, col+" = $"+strconv.Itoa(idx))
		args = append(args, val)
		idx++
	}
	if req.Title != nil {
		add("title", *req.Title)
	}
	if req.Content != nil {
		add("content", *req.Content)
	}
	if req.Source != nil {
		if *req.Source == "" {
			parts = append(parts, "source = NULL")
		} else {
			add("source", *req.Source)
		}
	}
	if len(args) == 0 {
		h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": "no_change"})
		return
	}

	q := "UPDATE stimuli SET " + strings.Join(parts, ", ") +
		" WHERE id = $" + strconv.Itoa(idx) + " AND tenant_id = $" + strconv.Itoa(idx+1)
	args = append(args, id, tenantID)
	if _, err := h.deps.DB.ExecContext(r.Context(), q, args...); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed",
			"Could not update stimulus", r)
		return
	}
	h.deps.Audit(r, &tenantID, auth.UserID, "stimuli.update", "stimulus", id)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": "updated"})
}

// stimulusContentLocked checks whether any exam_question_group references
// this stimulus from a published exam OR an exam that already has at
// least one attempt. Returns (true, message) when the library content
// must not change — even owner/admin should not alter the source while
// frozen snapshots reference it. Source-only metadata edits are
// permitted because snapshots do not include source.
func (h *Handler) stimulusContentLocked(ctx context.Context, stimulusID, tenantID string) (bool, string) {
	var publishedCount, attemptedCount int
	_ = h.deps.DB.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(CASE WHEN e.status = 'published' THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN EXISTS(
		           SELECT 1 FROM exam_attempts a WHERE a.exam_id = e.id
		       ) THEN 1 ELSE 0 END), 0)
		  FROM exam_question_groups g
		  JOIN exams e ON e.id = g.exam_id
		 WHERE g.stimulus_id = $1 AND g.tenant_id = $2`,
		stimulusID, tenantID,
	).Scan(&publishedCount, &attemptedCount)
	if publishedCount > 0 {
		return true, "Stimulus content is locked: it is referenced by a published exam. Library edits would silently desync from the frozen snapshot. Use sync-snapshot only on draft exams."
	}
	if attemptedCount > 0 {
		return true, "Stimulus content is locked: it is referenced by an exam that has student attempts. Frozen snapshots are absolutely locked once any submission exists."
	}
	return false, ""
}
