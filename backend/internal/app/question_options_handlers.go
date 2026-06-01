package app

import (
	"net/http"
	"strconv"
	"strings"
)

func (a *App) handleCreateOption(w http.ResponseWriter, r *http.Request) {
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
	qid := r.PathValue("questionId")

	// Verify the parent question belongs to this tenant AND the caller has
	// subject access. Without this check, a tenant-A user could attach an
	// option to a tenant-B question by guessing its UUID.
	auth := AuthFromContext(r.Context())
	if _, ok := a.requireQuestionWriteAccess(w, r, tenantID, auth, qid); !ok {
		return
	}

	var req struct {
		Content      string   `json:"content"`
		IsCorrect    bool     `json:"isCorrect"`
		SortOrder    *int     `json:"sortOrder"`
		PointsWeight *float64 `json:"pointsWeight"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		writeValidationError(w, map[string]string{"content": "Content is required"}, r)
		return
	}

	sortOrder := 0
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	} else {
		_ = a.db.QueryRowContext(r.Context(),
			`SELECT COALESCE(MAX(sort_order), -1) + 1 FROM exam_question_options WHERE question_id = $1`, qid,
		).Scan(&sortOrder)
	}

	// Post-state validation: load existing options + this new one and check
	// it doesn't break MCQ/TF invariants (e.g. 11th option, both TF correct).
	existing := a.loadOptions(r, qid)
	simulated := append(existing, questionOption{
		Content:      req.Content,
		IsCorrect:    req.IsCorrect,
		SortOrder:    sortOrder,
		PointsWeight: req.PointsWeight,
	})
	if errs, err := a.validateOptionsAfterMutation(r.Context(), tenantID, qid, simulated); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "validation_failed", "Could not validate options", r)
		return
	} else if len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	var id string
	err := a.db.QueryRowContext(r.Context(), `
		INSERT INTO exam_question_options
		    (tenant_id, question_id, content, is_correct, sort_order, points_weight)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		tenantID, qid, req.Content, req.IsCorrect, sortOrder, req.PointsWeight,
	).Scan(&id)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create option", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "options.create", "exam_question_option", id, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (a *App) handleUpdateOption(w http.ResponseWriter, r *http.Request) {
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
	oid := r.PathValue("optionId")

	auth := AuthFromContext(r.Context())
	questionID, ok := a.requireOptionWriteAccess(w, r, tenantID, auth, oid)
	if !ok {
		return
	}

	var req struct {
		Content      *string  `json:"content"`
		IsCorrect    *bool    `json:"isCorrect"`
		SortOrder    *int     `json:"sortOrder"`
		PointsWeight *float64 `json:"pointsWeight"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}

	// Post-state validation: simulate the option set after this update so
	// flipping isCorrect (e.g. on true_false) cannot break the invariants.
	if req.IsCorrect != nil || req.Content != nil {
		existing := a.loadOptions(r, questionID)
		simulated := make([]questionOption, len(existing))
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
		if errs, err := a.validateOptionsAfterMutation(r.Context(), tenantID, questionID, simulated); err != nil {
			writeErrorJSON(w, http.StatusInternalServerError, "validation_failed", "Could not validate options", r)
			return
		} else if len(errs) > 0 {
			writeValidationError(w, errs, r)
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
		writeJSON(w, http.StatusOK, map[string]any{"id": oid, "status": "no_change"})
		return
	}

	q := "UPDATE exam_question_options SET " + joinComma(parts) +
		" WHERE id = $" + strconv.Itoa(idx) +
		" AND tenant_id = $" + strconv.Itoa(idx+1)
	args = append(args, oid, tenantID)

	if _, err := a.db.ExecContext(r.Context(), q, args...); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not update option", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "options.update", "exam_question_option", oid, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": oid, "status": "updated"})
}

func (a *App) handleDeleteOption(w http.ResponseWriter, r *http.Request) {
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
	oid := r.PathValue("optionId")

	auth := AuthFromContext(r.Context())
	questionID, ok := a.requireOptionWriteAccess(w, r, tenantID, auth, oid)
	if !ok {
		return
	}

	// Post-state validation: simulate the option set after this delete so
	// removing an option below MCQ minimum (2) or removing the only correct
	// answer is blocked instead of leaving an unscoreable question.
	existing := a.loadOptions(r, questionID)
	simulated := make([]questionOption, 0, len(existing))
	for _, o := range existing {
		if o.ID != oid {
			simulated = append(simulated, o)
		}
	}
	if errs, err := a.validateOptionsAfterMutation(r.Context(), tenantID, questionID, simulated); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "validation_failed", "Could not validate options", r)
		return
	} else if len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	res, err := a.db.ExecContext(r.Context(),
		`DELETE FROM exam_question_options WHERE id = $1 AND tenant_id = $2`,
		oid, tenantID,
	)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed", "Could not delete option", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Option not found", r)
		return
	}
	a.audit(r.Context(), &tenantID, auth.UserID, "options.delete", "exam_question_option", oid, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": oid, "status": "deleted"})
}
