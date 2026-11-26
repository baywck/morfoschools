package exams

import (
	"database/sql"
	"errors"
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

// POST /api/v1/exams/{id}/questions/move
//
// Body: { questionId, sectionId?, groupId?, sortOrder? }
//
// Atomic move. sectionId / groupId / sortOrder are all individually
// optional; pass empty string to clear (set NULL on section_id /
// group_id). blueprint_slot_id is intentionally untouched.
func (h *Handler) HandleMoveQuestion(w http.ResponseWriter, r *http.Request) {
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
	if !h.RequireDraftExam(w, r, tenantID, examID) {
		return
	}
	auth := h.deps.AuthFromContext(r)

	var req struct {
		QuestionID string  `json:"questionId"`
		SectionID  *string `json:"sectionId"`
		GroupID    *string `json:"groupId"`
		SortOrder  *int    `json:"sortOrder"`
	}
	if err := h.readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if req.QuestionID == "" {
		h.deps.WriteValidation(w, map[string]string{"questionId": "questionId is required"}, r)
		return
	}

	// Verify the question belongs to this exam in this tenant.
	var qExamID string
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT exam_id::text FROM exam_questions WHERE id = $1 AND tenant_id = $2`,
		req.QuestionID, tenantID,
	).Scan(&qExamID); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Question not found", r)
		return
	}
	if qExamID != examID {
		h.deps.WriteValidation(w, map[string]string{"questionId": "Question does not belong to this exam"}, r)
		return
	}

	// Validate referenced section / group are owned by this exam (and
	// tenant) when set. Empty string = clear.
	if req.SectionID != nil && *req.SectionID != "" {
		var sectionExamID string
		if err := h.deps.DB.QueryRowContext(r.Context(),
			`SELECT exam_id::text FROM exam_sections WHERE id = $1 AND tenant_id = $2`,
			*req.SectionID, tenantID,
		).Scan(&sectionExamID); err != nil || sectionExamID != examID {
			h.deps.WriteValidation(w, map[string]string{"sectionId": "Section does not belong to this exam"}, r)
			return
		}
	}
	if req.GroupID != nil && *req.GroupID != "" {
		if errs := h.deps.ValidateGroupForExam(r.Context(), tenantID, examID, *req.GroupID); len(errs) > 0 {
			h.deps.WriteValidation(w, errs, r)
			return
		}
	}

	result, err := MoveQuestion(r.Context(), h.deps.DB, MoveQuestionInput{
		TenantID:   tenantID,
		QuestionID: req.QuestionID,
		SectionID:  req.SectionID,
		GroupID:    req.GroupID,
		SortOrder:  req.SortOrder,
	})
	if errors.Is(err, sql.ErrNoRows) {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Question not found", r)
		return
	}
	if errors.Is(err, ErrStimulusGroupConflict) {
		h.deps.WriteValidation(w, map[string]string{
			"groupId": "Question carries its own stimulus; detach it before adding to a group",
		}, r)
		return
	}
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "move_failed", "Could not move question", r)
		return
	}
	if !result.Changed {
		h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": req.QuestionID, "status": "no_change"})
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "questions.move", "exam_question", req.QuestionID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": req.QuestionID, "status": "moved"})
}

// POST /api/v1/exams/{id}/groups
//
// Body: { sectionId?, stimulusId?, name?, sortOrder? }
//
// Creates an exam_question_groups row. The group lives inside a
// section (Phase 9.8 — every group belongs to a section). When
// sectionId is omitted the handler defaults to the exam's first
// section (lowest sort_order, oldest created_at) so the canvas always
// renders new groups inside a usable container. When stimulusId is set
// we snapshot the stimulus title + body at this instant (matches the
// snapshot-on-use lifecycle from ADR-0010). The lifecycle of the
// snapshot follows the parent exam's status; refresh is via a separate
// endpoint (handleSyncStimulusSnapshot in stimuli.go).
