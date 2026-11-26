package exams

import (
	"net/http"
	"strconv"
	"strings"
)

func (h *Handler) HandleCreateOption(w http.ResponseWriter, r *http.Request) {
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
	qid := r.PathValue("questionId")

	// Verify the parent question belongs to this tenant AND the caller has
	// subject access. Without this check, a tenant-A user could attach an
	// option to a tenant-B question by guessing its UUID.
	auth := h.deps.AuthFromContext(r)
	examID, ok := h.RequireQuestionWriteAccess(w, r, tenantID, auth, qid)
	if !ok {
		return
	}
	// Structural change: adding an answer choice alters what students see;
	// allowed only while the exam is a draft (wording edits stay open).
	if !h.RequireDraftExam(w, r, tenantID, examID) {
		return
	}

	var req struct {
		Content      string   `json:"content"`
		IsCorrect    bool     `json:"isCorrect"`
		SortOrder    *int     `json:"sortOrder"`
		PointsWeight *float64 `json:"pointsWeight"`
	}
	if err := h.readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		h.deps.WriteValidation(w, map[string]string{"content": "Content is required"}, r)
		return
	}

	sortOrder := 0
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	} else {
		_ = h.deps.DB.QueryRowContext(r.Context(),
			`SELECT COALESCE(MAX(sort_order), -1) + 1 FROM exam_question_options WHERE question_id = $1`, qid,
		).Scan(&sortOrder)
	}

	// Post-state validation: load existing options + this new one and check
	// it doesn't break MCQ/TF invariants (e.g. 11th option, both TF correct).
	existing := h.LoadOptions(r, qid)
	simulated := append(existing, QuestionOption{
		Content:      req.Content,
		IsCorrect:    req.IsCorrect,
		SortOrder:    sortOrder,
		PointsWeight: req.PointsWeight,
	})
	if errs, err := h.ValidateOptionsAfterMutation(r.Context(), tenantID, qid, simulated); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "validation_failed", "Could not validate options", r)
		return
	} else if len(errs) > 0 {
		h.deps.WriteValidation(w, errs, r)
		return
	}

	var id string
	err := h.deps.DB.QueryRowContext(r.Context(), `
		INSERT INTO exam_question_options
		    (tenant_id, question_id, content, is_correct, sort_order, points_weight)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		tenantID, qid, req.Content, req.IsCorrect, sortOrder, req.PointsWeight,
	).Scan(&id)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create option", r)
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "options.create", "exam_question_option", id)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (h *Handler) HandleUpdateOption(w http.ResponseWriter, r *http.Request) {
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
	oid := r.PathValue("optionId")

	auth := h.deps.AuthFromContext(r)
	questionID, _, ok := h.RequireOptionWriteAccess(w, r, tenantID, auth, oid)
	if !ok {
		return
	}

	var req struct {
		Content      *string  `json:"content"`
		IsCorrect    *bool    `json:"isCorrect"`
		SortOrder    *int     `json:"sortOrder"`
		PointsWeight *float64 `json:"pointsWeight"`
	}
	if err := h.readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}

	// Post-state validation: simulate the option set after this update so
	// flipping isCorrect (e.g. on true_false) cannot break the invariants.
	if req.IsCorrect != nil || req.Content != nil {
		existing := h.LoadOptions(r, questionID)
		simulated := make([]QuestionOption, len(existing))
		copy(simulated, existing)
		for i := range simulated {
			if simulated[i].ID == oid {
				if req.Content != nil {
					simulated[i].Content = *req.Content
				}
				if req.IsCorrect != nil {
					simulated[i].IsCorrect = *req.IsCorrect
				}
				break
			}
		}
		if errs, err := h.ValidateOptionsAfterMutation(r.Context(), tenantID, questionID, simulated); err != nil {
			h.deps.WriteError(w, http.StatusInternalServerError, "validation_failed", "Could not validate options", r)
			return
		} else if len(errs) > 0 {
			h.deps.WriteValidation(w, errs, r)
			return
		}
	}

	parts := []string{}
	args := []any{}
	idx := 1
	add := func(col string, val any) {
		parts = append(parts, col+" = $"+strconv.Itoa(idx))
		args = append(args, val)
		idx++
	}
	if req.Content != nil {
		add("content", *req.Content)
	}
	if req.IsCorrect != nil {
		add("is_correct", *req.IsCorrect)
	}
	if req.SortOrder != nil {
		add("sort_order", *req.SortOrder)
	}
	if req.PointsWeight != nil {
		add("points_weight", *req.PointsWeight)
	}
	if len(parts) == 0 {
		h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": oid, "status": "no_change"})
		return
	}

	q := "UPDATE exam_question_options SET " + joinComma(parts) +
		" WHERE id = $" + strconv.Itoa(idx) +
		" AND tenant_id = $" + strconv.Itoa(idx+1)
	args = append(args, oid, tenantID)

	if _, err := h.deps.DB.ExecContext(r.Context(), q, args...); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update option", r)
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "options.update", "exam_question_option", oid)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": oid, "status": "updated"})
}

func (h *Handler) HandleDeleteOption(w http.ResponseWriter, r *http.Request) {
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
	oid := r.PathValue("optionId")

	auth := h.deps.AuthFromContext(r)
	questionID, examID, ok := h.RequireOptionWriteAccess(w, r, tenantID, auth, oid)
	if !ok {
		return
	}
	// Destructive on a live exam: exam_responses reference options; deleting
	// one from a published/archived exam corrupts recorded answers.
	if !h.RequireDraftExam(w, r, tenantID, examID) {
		return
	}

	// Post-state validation: simulate the option set after this delete so
	// removing an option below MCQ minimum (2) or removing the only correct
	// answer is blocked instead of leaving an unscoreable question.
	existing := h.LoadOptions(r, questionID)
	simulated := make([]QuestionOption, 0, len(existing))
	for _, o := range existing {
		if o.ID != oid {
			simulated = append(simulated, o)
		}
	}
	if errs, err := h.ValidateOptionsAfterMutation(r.Context(), tenantID, questionID, simulated); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "validation_failed", "Could not validate options", r)
		return
	} else if len(errs) > 0 {
		h.deps.WriteValidation(w, errs, r)
		return
	}

	res, err := h.deps.DB.ExecContext(r.Context(),
		`DELETE FROM exam_question_options WHERE id = $1 AND tenant_id = $2`,
		oid, tenantID,
	)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "delete_failed", "Could not delete option", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Option not found", r)
		return
	}
	h.deps.Audit(r, &tenantID, auth.UserID, "options.delete", "exam_question_option", oid)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": oid, "status": "deleted"})
}
