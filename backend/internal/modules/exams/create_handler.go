package exams

import "net/http"

func (h *Handler) HandleCreateExam(w http.ResponseWriter, r *http.Request) {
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
		Title                 string   `json:"title"`
		Description           string   `json:"description"`
		SubjectID             *string  `json:"subjectId"`
		GradeLevel            *string  `json:"gradeLevel"`
		ExamType              string   `json:"examType"`
		DurationMinutes       *int     `json:"durationMinutes"`
		MaxScore              *float64 `json:"maxScore"`
		PassingScore          *float64 `json:"passingScore"`
		ShuffleQuestions      bool     `json:"shuffleQuestions"`
		ShuffleOptions        bool     `json:"shuffleOptions"`
		ShowResultImmediately bool     `json:"showResultImmediately"`
		UsesKisiKisi          *bool    `json:"usesKisiKisi"`
	}
	if err := h.readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	fields := map[string]string{}
	if req.Title == "" {
		fields["title"] = "Title is required"
	}
	if req.ExamType == "" {
		req.ExamType = "quiz"
	}
	// usesKisiKisi defaults to false (boolean column has DB default).
	// Per ADR-0012 fresh exams start with the toggle off; applying a
	// blueprint flips it on as a side effect of clone_blueprint_to_exam.
	usesKisiKisi := false
	if req.UsesKisiKisi != nil {
		usesKisiKisi = *req.UsesKisiKisi
	}
	if req.GradeLevel != nil {
		for key, message := range h.deps.ValidateGradeLevel(r, tenantID, *req.GradeLevel) {
			fields[key] = message
		}
	}
	if req.DurationMinutes != nil && (*req.DurationMinutes < 0 || *req.DurationMinutes > 9999) {
		fields["durationMinutes"] = "Duration must be a maximum of 4 digits"
	}
	if len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	// Phase 9.5 retrofit: ownership + collaborator model governs writes,
	// not subject membership. Anyone with `exams:write` in the active
	// tenant can create an exam; they automatically become owner. The
	// optional subjectId is now read-fallback metadata only — we still
	// validate it belongs to the tenant so the FK insert won't fail.
	if req.SubjectID != nil && *req.SubjectID != "" {
		var subjectExists bool
		_ = h.deps.DB.QueryRowContext(r.Context(),
			`SELECT EXISTS(SELECT 1 FROM subjects WHERE id = $1 AND tenant_id = $2)`,
			*req.SubjectID, tenantID,
		).Scan(&subjectExists)
		if !subjectExists {
			h.deps.WriteValidation(w, map[string]string{
				"subjectId": "Subject not found in this tenant",
			}, r)
			return
		}
	}

	maxScore := 100.0
	if req.MaxScore != nil {
		maxScore = *req.MaxScore
	}
	passingScore := 70.0
	if req.PassingScore != nil {
		passingScore = *req.PassingScore
	}

	// Per Phase 9.8 UX rewrite: every exam must have at least one section.
	// Auto-create "Section 1" inside the same transaction so the canvas
	// always has a container ready when the user lands on the detail page.
	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create exam", r)
		return
	}
	defer tx.Rollback()

	var id string
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO exams (
		    tenant_id, title, description, subject_id, grade_level, exam_type,
		    duration_minutes, max_score, passing_score,
		    shuffle_questions, shuffle_options, show_result_immediately,
		    created_by, owner_user_id, status, uses_kisi_kisi
		) VALUES ($1, $2, NULLIF($3,''), NULLIF($4,'')::uuid, NULLIF($5,''), $6,
		          $7, $8, $9, $10, $11, $12, $13, $13, 'draft', $14)
		RETURNING id`,
		tenantID, req.Title, req.Description, ptrToString(req.SubjectID), ptrToString(req.GradeLevel), req.ExamType,
		req.DurationMinutes, maxScore, passingScore,
		req.ShuffleQuestions, req.ShuffleOptions, req.ShowResultImmediately,
		auth.UserID, usesKisiKisi,
	).Scan(&id)
	if err != nil {
		h.deps.Logger.Error("create exam failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create exam", r)
		return
	}

	var defaultSectionID string
	if err := tx.QueryRowContext(r.Context(), `
		INSERT INTO exam_sections (tenant_id, exam_id, title, sort_order)
		VALUES ($1, $2, 'Section 1', 0)
		RETURNING id`,
		tenantID, id,
	).Scan(&defaultSectionID); err != nil {
		h.deps.Logger.Error("create default section failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create default section", r)
		return
	}

	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not finalize exam create", r)
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "exams.create", "exam", id)
	h.deps.Audit(r, &tenantID, auth.UserID, "exam_sections.create", "exam_section", defaultSectionID)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{
		"id":               id,
		"status":           "draft",
		"usesKisiKisi":     usesKisiKisi,
		"defaultSectionId": defaultSectionID,
	})
}
