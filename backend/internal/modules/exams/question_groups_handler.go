package exams

import (
	"database/sql"
	"net/http"
)

// Question moves + question groups (ADR-0012).
//
// The drag-and-drop canvas needs an atomic per-question reposition that
// updates section_id / group_id / sort_order in one round-trip without
// touching the slot binding (kisi-kisi anchoring is pedagogical, not
// visual). Plus light CRUD for exam_question_groups so users can create
// stimulus clusters and the AKM auto-grouping path has somewhere to
// hang its writes.
//
// Reordering policy: the caller (frontend) is responsible for sortOrder
// values. When multiple questions need to shift, the frontend computes
// the new order locally and sends one move call per affected question.
// The backend does NOT propagate transitive shifts; that keeps each
// move O(1) and avoids the "reorder one, server rewrites N rows"
// pattern that fights optimistic UI.

// GET /api/v1/exams/{id}/groups
//
// Returns the exam_question_groups for this exam plus stimulus snapshot
// summary and a question_count per group. Used by the inline accordion
// canvas (ADR-0012 UX rewrite) to render group cards and let users pick
// existing groups when binding a question.
func (h *Handler) HandleListExamGroups(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	examID := r.PathValue("id")
	if !h.deps.RequireExamAccess(w, r, examID, ActionRead) {
		return
	}

	rows, err := h.deps.DB.QueryContext(r.Context(), `
		SELECT g.id::text, g.section_id::text, g.stimulus_id::text,
		       g.stimulus_title_snapshot, g.stimulus_body_snapshot,
		       g.group_type, g.display_order, g.created_at::text,
		       (SELECT COUNT(*) FROM exam_questions q WHERE q.group_id = g.id)
		  FROM exam_question_groups g
		 WHERE g.exam_id = $1 AND g.tenant_id = $2
		 ORDER BY g.display_order, g.created_at`,
		examID, tenantID,
	)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load groups", r)
		return
	}
	defer rows.Close()

	type groupRow struct {
		ID                    string  `json:"id"`
		SectionID             *string `json:"sectionId,omitempty"`
		StimulusID            *string `json:"stimulusId,omitempty"`
		StimulusTitleSnapshot *string `json:"stimulusTitleSnapshot,omitempty"`
		StimulusBodySnapshot  *string `json:"stimulusBodySnapshot,omitempty"`
		GroupType             string  `json:"groupType"`
		DisplayOrder          int     `json:"displayOrder"`
		QuestionCount         int     `json:"questionCount"`
		CreatedAt             string  `json:"createdAt"`
	}

	out := make([]groupRow, 0)
	for rows.Next() {
		var g groupRow
		var sectionID, stimulusID, titleSnap, bodySnap sql.NullString
		if err := rows.Scan(
			&g.ID, &sectionID, &stimulusID,
			&titleSnap, &bodySnap,
			&g.GroupType, &g.DisplayOrder, &g.CreatedAt,
			&g.QuestionCount,
		); err != nil {
			continue
		}
		if sectionID.Valid && sectionID.String != "" {
			v := sectionID.String
			g.SectionID = &v
		}
		if stimulusID.Valid && stimulusID.String != "" {
			v := stimulusID.String
			g.StimulusID = &v
		}
		if titleSnap.Valid {
			v := titleSnap.String
			g.StimulusTitleSnapshot = &v
		}
		if bodySnap.Valid {
			v := bodySnap.String
			g.StimulusBodySnapshot = &v
		}
		out = append(out, g)
	}
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

// POST /api/v1/exams/{id}/questions/move
//
// Body: { questionId, sectionId?, groupId?, sortOrder? }
//
// Atomic move. sectionId / groupId / sortOrder are all individually
// optional; pass empty string to clear (set NULL on section_id /
// group_id). blueprint_slot_id is intentionally untouched.

func (h *Handler) HandleCreateQuestionGroup(w http.ResponseWriter, r *http.Request) {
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

	var req struct {
		SectionID  *string `json:"sectionId"`
		StimulusID *string `json:"stimulusId"`
		Name       string  `json:"name"`
		SortOrder  *int    `json:"sortOrder"`
	}
	if err := h.readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	// Resolve section. Caller may pass an explicit sectionId; otherwise
	// fall back to the exam's first section (matches Phase 9.8
	// section-mandatory rule). Empty string is treated the same as
	// missing so the frontend can use a single helper signature.
	sectionID := ""
	if req.SectionID != nil && *req.SectionID != "" {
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
		sectionID = *req.SectionID
	} else {
		if err := h.deps.DB.QueryRowContext(r.Context(), `
			SELECT id::text FROM exam_sections
			 WHERE exam_id = $1 AND tenant_id = $2
			 ORDER BY sort_order ASC, created_at ASC
			 LIMIT 1`,
			examID, tenantID,
		).Scan(&sectionID); err != nil {
			h.deps.WriteValidation(w, map[string]string{
				"sectionId": "Exam has no section to host this group",
			}, r)
			return
		}
	}

	// Resolve display order. Default to MAX + 1.
	displayOrder := 0
	if req.SortOrder != nil {
		displayOrder = *req.SortOrder
	} else if req.SectionID != nil && *req.SectionID != "" {
		// Section-unified: avoid colliding with standalone questions in
		// the same section. Frontend canvas interleaves groups +
		// standalones by their order field, so positions must be unique
		// across both kinds.
		displayOrder = h.deps.NextSectionPosition(r.Context(), h.deps.DB, *req.SectionID)
	} else {
		_ = h.deps.DB.QueryRowContext(r.Context(),
			`SELECT COALESCE(MAX(display_order), -1) + 1 FROM exam_question_groups WHERE exam_id = $1 AND tenant_id = $2`,
			examID, tenantID,
		).Scan(&displayOrder)
	}

	groupType := "standalone"
	stimulusIDArg := ""
	titleSnap := ""
	bodySnap := ""
	if req.StimulusID != nil && *req.StimulusID != "" {
		if errs := h.deps.ValidateStimulusForExam(r.Context(), tenantID, examID, *req.StimulusID); len(errs) > 0 {
			h.deps.WriteValidation(w, errs, r)
			return
		}
		// Snapshot title + body at create time.
		if err := h.deps.DB.QueryRowContext(r.Context(),
			`SELECT title, content FROM stimuli WHERE id = $1 AND tenant_id = $2`,
			*req.StimulusID, tenantID,
		).Scan(&titleSnap, &bodySnap); err != nil {
			h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not load stimulus snapshot", r)
			return
		}
		stimulusIDArg = *req.StimulusID
		groupType = "stimulus"
	}

	var id string
	err := h.deps.DB.QueryRowContext(r.Context(), `
		INSERT INTO exam_question_groups (
		    tenant_id, exam_id, section_id, stimulus_id,
		    stimulus_title_snapshot, stimulus_body_snapshot,
		    group_type, display_order
		) VALUES ($1, $2, $3, NULLIF($4,'')::uuid,
		          NULLIF($5,''), NULLIF($6,''),
		          $7, $8)
		RETURNING id`,
		tenantID, examID, sectionID, stimulusIDArg,
		titleSnap, bodySnap,
		groupType, displayOrder,
	).Scan(&id)
	if err != nil {
		h.deps.Logger.Error("create question group failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create group", r)
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "groups.create", "exam_question_group", id)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{
		"id":           id,
		"sectionId":    sectionID,
		"groupType":    groupType,
		"displayOrder": displayOrder,
	})
}

// PATCH /api/v1/groups/{groupId}
//
// Update display_order, stimulus reassignment, or re-snapshot from
// library. Name is not yet a column (kept minimal); reserved for a
// later migration if users ask for explicit group titles.

func (h *Handler) HandleDeleteQuestionGroup(w http.ResponseWriter, r *http.Request) {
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

	var examID, examStatus string
	if err := h.deps.DB.QueryRowContext(r.Context(), `
		SELECT g.exam_id::text, e.status
		  FROM exam_question_groups g
		  JOIN exams e ON e.id = g.exam_id
		 WHERE g.id = $1 AND g.tenant_id = $2`,
		groupID, tenantID,
	).Scan(&examID, &examStatus); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Group not found", r)
		return
	}
	if !h.deps.RequireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if examStatus != "draft" {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state", "Cannot delete groups on a non-draft exam", r)
		return
	}
	auth := h.deps.AuthFromContext(r)

	res, err := h.deps.DB.ExecContext(r.Context(),
		`DELETE FROM exam_question_groups WHERE id = $1 AND tenant_id = $2`,
		groupID, tenantID,
	)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "delete_failed", "Could not delete group", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Group not found", r)
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "groups.delete", "exam_question_group", groupID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": groupID, "status": "deleted"})
}
