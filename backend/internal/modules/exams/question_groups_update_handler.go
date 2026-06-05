package exams

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
)

func (h *Handler) HandleUpdateQuestionGroup(w http.ResponseWriter, r *http.Request) {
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
	groupID := r.PathValue("groupId")

	// Resolve parent exam for layered access check.
	var examID string
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT exam_id::text FROM exam_question_groups WHERE id = $1 AND tenant_id = $2`,
		groupID, tenantID,
	).Scan(&examID); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Group not found", r)
		return
	}
	if !h.deps.RequireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	auth := h.deps.AuthFromContext(r)

	var req struct {
		SectionID     *string `json:"sectionId"`
		StimulusID    *string `json:"stimulusId"`
		ResyncSnap    bool    `json:"resyncSnapshot"`
		SortOrder     *int    `json:"sortOrder"`
		TitleSnapshot *string `json:"titleSnapshot"`
		BodySnapshot  *string `json:"bodySnapshot"`
		// saveToLibrary=true: after applying any snapshot edits, create
		// a new shared stimulus row from the resulting title+body and
		// link this group to it. Lets users opt their group's passage
		// into the cross-exam library without leaving the group editor.
		// saveToLibrary=false: only update local snapshot, no library row.
		SaveToLibrary bool `json:"saveToLibrary"`
	}
	if err := h.readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	parts := []string{"updated_at = now()"}
	args := []any{}
	idx := 1
	add := func(col string, val any) {
		parts = append(parts, col+" = $"+strconv.Itoa(idx))
		args = append(args, val)
		idx++
	}

	// Optional section move. Empty string clears the binding (group
	// becomes section-less); a non-empty value must reference a
	// section owned by the same exam + tenant. This unblocks the
	// deferred "drag a group between sections" item from Phase 9.7.
	if req.SectionID != nil {
		if *req.SectionID == "" {
			parts = append(parts, "section_id = NULL")
		} else {
			var sectionExamID string
			if err := h.deps.DB.QueryRowContext(r.Context(),
				`SELECT exam_id::text FROM exam_sections WHERE id = $1 AND tenant_id = $2`,
				*req.SectionID, tenantID,
			).Scan(&sectionExamID); err != nil || sectionExamID != examID {
				h.deps.WriteValidation(w, map[string]string{
					"sectionId": "Section does not belong to this exam",
				}, r)
				return
			}
			add("section_id", *req.SectionID)
		}
	}

	if req.SortOrder != nil {
		add("display_order", *req.SortOrder)
	}
	if req.StimulusID != nil {
		if *req.StimulusID == "" {
			parts = append(parts, "stimulus_id = NULL")
			parts = append(parts, "stimulus_title_snapshot = NULL")
			parts = append(parts, "stimulus_body_snapshot = NULL")
			parts = append(parts, "group_type = 'standalone'")
		} else {
			if errs := h.deps.ValidateStimulusForExam(r.Context(), tenantID, examID, *req.StimulusID); len(errs) > 0 {
				h.deps.WriteValidation(w, errs, r)
				return
			}
			var title, body string
			if err := h.deps.DB.QueryRowContext(r.Context(),
				`SELECT title, content FROM stimuli WHERE id = $1 AND tenant_id = $2`,
				*req.StimulusID, tenantID,
			).Scan(&title, &body); err != nil {
				h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not load stimulus snapshot", r)
				return
			}
			add("stimulus_id", *req.StimulusID)
			add("stimulus_title_snapshot", title)
			add("stimulus_body_snapshot", body)
			parts = append(parts, "group_type = 'stimulus'")
		}
	} else if req.ResyncSnap {
		// Re-snapshot from the existing stimulus_id (only on draft exams;
		// the trigger / handler chain guarantees we only land here when
		// the parent allows it). For simplicity we rely on the parent
		// access check covering authoring rights.
		var stimID, title, body string
		if err := h.deps.DB.QueryRowContext(r.Context(), `
			SELECT s.id::text, s.title, s.content
			  FROM exam_question_groups g
			  JOIN stimuli s ON s.id = g.stimulus_id
			 WHERE g.id = $1 AND g.tenant_id = $2`,
			groupID, tenantID,
		).Scan(&stimID, &title, &body); err != nil {
			h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Group has no stimulus to resync", r)
			return
		}
		add("stimulus_title_snapshot", title)
		add("stimulus_body_snapshot", body)
	}

	// Direct snapshot edit — lets the user edit the group's stimulus
	// content inline without round-tripping through the master stimuli
	// row. Snapshot model already isolates this from other groups that
	// reference the same master row, so it's safe.
	if req.TitleSnapshot != nil {
		add("stimulus_title_snapshot", *req.TitleSnapshot)
	}
	if req.BodySnapshot != nil {
		add("stimulus_body_snapshot", *req.BodySnapshot)
		// If the user is writing inline body without a master stimulus,
		// flip group_type to 'stimulus' so it shows the stimulus header.
		parts = append(parts, "group_type = 'stimulus'")
	}

	if len(args) == 0 && req.StimulusID == nil && req.SectionID == nil && req.TitleSnapshot == nil && req.BodySnapshot == nil {
		h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": groupID, "status": "no_change"})
		return
	}

	q := "UPDATE exam_question_groups SET " + joinComma(parts) +
		" WHERE id = $" + strconv.Itoa(idx) +
		" AND tenant_id = $" + strconv.Itoa(idx+1)
	args = append(args, groupID, tenantID)
	if _, err := h.deps.DB.ExecContext(r.Context(), q, args...); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update group", r)
		return
	}

	// Optional library promotion. After snapshot is committed, read it
	// back, create a shared stimulus row, and link the group to it. This
	// is the explicit 'masukkan ke library' opt-in path. Idempotent: if
	// already linked to a shared stimulus we update the master row
	// instead of duplicating.
	var libraryStimulusID *string
	if req.SaveToLibrary {
		var curTitle, curBody string
		var curStimulusID sql.NullString
		var curLifecycle sql.NullString
		_ = h.deps.DB.QueryRowContext(r.Context(), `
			SELECT COALESCE(g.stimulus_title_snapshot,''), COALESCE(g.stimulus_body_snapshot,''), g.stimulus_id, s.lifecycle
			  FROM exam_question_groups g
			  LEFT JOIN stimuli s ON s.id = g.stimulus_id
			 WHERE g.id = $1 AND g.tenant_id = $2`,
			groupID, tenantID,
		).Scan(&curTitle, &curBody, &curStimulusID, &curLifecycle)
		if strings.TrimSpace(curTitle) == "" || strings.TrimSpace(curBody) == "" {
			h.deps.WriteError(w, http.StatusBadRequest, "invalid_request",
				"Stimulus title + body harus diisi sebelum dimasukkan ke library", r)
			return
		}
		if curStimulusID.Valid && curLifecycle.String == "shared" {
			// Already in library — update master row in place.
			_, _ = h.deps.DB.ExecContext(r.Context(),
				`UPDATE stimuli SET title=$1, content=$2, updated_at=now() WHERE id=$3 AND tenant_id=$4`,
				curTitle, curBody, curStimulusID.String, tenantID)
			libraryStimulusID = &curStimulusID.String
		} else {
			// Create new shared stimulus + relink group.
			var newStimID string
			if err := h.deps.DB.QueryRowContext(r.Context(), `
				INSERT INTO stimuli (tenant_id, owner_user_id, type, title, content, lifecycle)
				VALUES ($1, $2, 'text', $3, $4, 'shared')
				RETURNING id::text`,
				tenantID, auth.UserID, curTitle, curBody,
			).Scan(&newStimID); err != nil {
				h.deps.WriteError(w, http.StatusInternalServerError, "library_promote_failed",
					"Could not create shared stimulus", r)
				return
			}
			_, _ = h.deps.DB.ExecContext(r.Context(),
				`UPDATE exam_question_groups SET stimulus_id = $1, group_type = 'stimulus', updated_at = now()
				 WHERE id = $2 AND tenant_id = $3`,
				newStimID, groupID, tenantID)
			libraryStimulusID = &newStimID
		}
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "groups.update", "exam_question_group", groupID)
	resp := map[string]any{"id": groupID, "status": "updated"}
	if libraryStimulusID != nil {
		resp["libraryStimulusId"] = *libraryStimulusID
	}
	h.deps.WriteJSON(w, http.StatusOK, resp)
}

// DELETE /api/v1/groups/{groupId}
//
// Allowed only while the parent exam is in draft. ON DELETE SET NULL
// on exam_questions.group_id releases the linked questions; they
// remain in the exam at root level.
