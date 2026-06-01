package exams

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

func (h *Handler) HandleUpdateExam(w http.ResponseWriter, r *http.Request) {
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
	if examID == "" {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Exam ID is required", r)
		return
	}
	// Layered access: owner / collaborator(editor) / admin / subject fallback.
	// Replaces the prior subject-only gate per ADR-0009.
	if !h.deps.RequireExamAccess(w, r, examID, ActionWrite) {
		return
	}

	var current struct {
		Status       string
		SubjectID    *string
		GradeLevel   *string
		UsesKisiKisi bool
	}
	err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT status, subject_id::text, grade_level, uses_kisi_kisi FROM exams WHERE id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&current.Status, &current.SubjectID, &current.GradeLevel, &current.UsesKisiKisi)
	if err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Exam not found", r)
		return
	}

	auth := h.deps.AuthFromContext(r)

	var req struct {
		Title                 *string  `json:"title"`
		Description           *string  `json:"description"`
		SubjectID             *string  `json:"subjectId"`
		GradeLevel            *string  `json:"gradeLevel"`
		ExamType              *string  `json:"examType"`
		DurationMinutes       *int     `json:"durationMinutes"`
		MaxScore              *float64 `json:"maxScore"`
		PassingScore          *float64 `json:"passingScore"`
		ShuffleQuestions      *bool    `json:"shuffleQuestions"`
		ShuffleOptions        *bool    `json:"shuffleOptions"`
		ShowResultImmediately *bool    `json:"showResultImmediately"`
		UsesKisiKisi          *bool    `json:"usesKisiKisi"`
	}
	if err := h.readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	immutableFields := map[string]string{}
	if req.SubjectID != nil {
		currentSubject := ""
		if current.SubjectID != nil {
			currentSubject = *current.SubjectID
		}
		if strings.TrimSpace(*req.SubjectID) != currentSubject {
			immutableFields["subjectId"] = "Subject cannot be changed after exam creation"
		}
	}
	if req.GradeLevel != nil {
		currentGrade := ""
		if current.GradeLevel != nil {
			currentGrade = *current.GradeLevel
		}
		if strings.TrimSpace(*req.GradeLevel) != currentGrade {
			immutableFields["gradeLevel"] = "Grade cannot be changed after exam creation"
		}
		if fields := h.deps.ValidateGradeLevel(r, tenantID, *req.GradeLevel); len(fields) > 0 {
			for k, v := range fields {
				immutableFields[k] = v
			}
		}
	}
	if len(immutableFields) > 0 {
		h.deps.WriteValidation(w, immutableFields, r)
		return
	}

	// Kisi-kisi toggle gate (ADR-0012). Same admin override contract as
	// ADR-0012 toggle flips: platform/master admin can change toggle on a
	// non-draft exam; everyone else needs the exam in draft. Slots and
	// slot bindings are PRESERVED on disable — just bypass enforcement.
	var toggleWarning string
	var toggleHint string
	if req.UsesKisiKisi != nil && *req.UsesKisiKisi != current.UsesKisiKisi {
		if current.Status != "draft" && !h.deps.IsAdminOverrideRole(auth) {
			h.deps.WriteError(w, http.StatusConflict, "invalid_state",
				"Kisi-kisi toggle can only change while exam is draft", r)
			return
		}
		isDisable := current.UsesKisiKisi && !*req.UsesKisiKisi
		if isDisable {
			var boundCount int
			_ = h.deps.DB.QueryRowContext(r.Context(), `
				SELECT COUNT(*) FROM exam_questions q
				 WHERE q.exam_id = $1 AND q.tenant_id = $2 AND q.blueprint_slot_id IS NOT NULL`,
				examID, tenantID,
			).Scan(&boundCount)
			if boundCount > 0 {
				toggleWarning = fmt.Sprintf("%d question(s) remain bound to kisi-kisi slots; coverage gate is now disabled but bindings are preserved.", boundCount)
			}
		}
		isEnable := !current.UsesKisiKisi && *req.UsesKisiKisi
		if isEnable {
			// Hint to the frontend: when the exam already has questions
			// but no blueprint, the user will land on an empty canvas.
			// Surface a CTA to apply a template or generate from existing.
			var questionCount, blueprintCount int
			_ = h.deps.DB.QueryRowContext(r.Context(),
				`SELECT COUNT(*) FROM exam_questions WHERE exam_id = $1 AND tenant_id = $2`,
				examID, tenantID,
			).Scan(&questionCount)
			_ = h.deps.DB.QueryRowContext(r.Context(),
				`SELECT COUNT(*) FROM exam_blueprints WHERE exam_id = $1 AND tenant_id = $2`,
				examID, tenantID,
			).Scan(&blueprintCount)
			if questionCount > 0 && blueprintCount == 0 {
				toggleHint = "Apply a blueprint template or generate kisi-kisi from existing questions to anchor your slots."
			}
		}
	}

	// If the caller is reassigning to a different subject, re-check teacher
	// subject access against the NEW subject. A teacher with access to the
	// current subject must not be able to move the exam onto a subject they
	// are not assigned to.
	if req.SubjectID != nil && *req.SubjectID != "" {
		curSubject := ""
		if current.SubjectID != nil {
			curSubject = *current.SubjectID
		}
		if *req.SubjectID != curSubject {
			if !h.deps.RequireSubjectAccess(w, r, tenantID, auth, *req.SubjectID) {
				return
			}
		}
	}

	// Build a partial UPDATE. We assemble in code rather than Squirrel-style
	// to keep the dependency-free style of the rest of the project.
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
	if req.Description != nil {
		add("description", *req.Description)
	}
	if req.SubjectID != nil {
		if *req.SubjectID == "" {
			parts = append(parts, "subject_id = NULL")
		} else {
			add("subject_id", *req.SubjectID)
		}
	}
	if req.GradeLevel != nil {
		if strings.TrimSpace(*req.GradeLevel) == "" {
			parts = append(parts, "grade_level = NULL")
		} else {
			add("grade_level", strings.TrimSpace(*req.GradeLevel))
		}
	}
	if req.ExamType != nil {
		add("exam_type", *req.ExamType)
	}
	if req.DurationMinutes != nil {
		if *req.DurationMinutes < 0 || *req.DurationMinutes > 9999 {
			h.deps.WriteValidation(w, map[string]string{"durationMinutes": "Duration must be a maximum of 4 digits"}, r)
			return
		}
		add("duration_minutes", *req.DurationMinutes)
	}
	if req.MaxScore != nil {
		add("max_score", *req.MaxScore)
	}
	if req.PassingScore != nil {
		add("passing_score", *req.PassingScore)
	}
	if req.ShuffleQuestions != nil {
		add("shuffle_questions", *req.ShuffleQuestions)
	}
	if req.ShuffleOptions != nil {
		add("shuffle_options", *req.ShuffleOptions)
	}
	if req.ShowResultImmediately != nil {
		add("show_result_immediately", *req.ShowResultImmediately)
	}
	if req.UsesKisiKisi != nil && *req.UsesKisiKisi != current.UsesKisiKisi {
		add("uses_kisi_kisi", *req.UsesKisiKisi)
	}

	if len(args) == 0 {
		h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": examID, "status": "no_change"})
		return
	}

	q := "UPDATE exams SET " + joinComma(parts) +
		" WHERE id = $" + strconv.Itoa(idx) +
		" AND tenant_id = $" + strconv.Itoa(idx+1)
	args = append(args, examID, tenantID)

	if _, err := h.deps.DB.ExecContext(r.Context(), q, args...); err != nil {
		h.deps.Logger.Error("update exam failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update exam", r)
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "exams.update", "exam", examID)
	resp := map[string]any{"id": examID, "status": "updated"}
	if toggleWarning != "" {
		resp["warning"] = toggleWarning
	}
	if toggleHint != "" {
		resp["hint"] = toggleHint
	}
	h.deps.WriteJSON(w, http.StatusOK, resp)
}
