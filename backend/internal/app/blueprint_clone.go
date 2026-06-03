package app

import (
	"net/http"
	"strings"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

// Blueprint clone — apply a blueprint_template to an exam, creating an
// exam_blueprints + exam_blueprint_slots snapshot per ADR-0010.
//
// This is the bridge between the library (templates) and per-exam
// authoring (exam blueprints). After clone:
//   - exam.exam_blueprints row exists with source_template_id +
//     source_template_version pointing to the template at clone time
//   - exam_blueprint_slots mirror the template_slots field-by-field
//   - subsequent template edits do NOT propagate to the exam blueprint

// handleCloneBlueprintToExam implements:
//   POST /api/v1/exams/{id}/blueprint/clone
//   Body: { "templateId": "uuid", "replace": false }
//
// Errors:
//   - 404 if template or exam not found / no access
//   - 409 if exam already has a blueprint and replace=false
//   - 409 if exam is not in 'draft' status (cannot mutate published exams)

func (a *App) handleCloneBlueprintToExam(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	var req struct {
		TemplateID string `json:"templateId"`
		Replace    bool   `json:"replace"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if req.TemplateID == "" {
		writeValidationError(w, map[string]string{"templateId": "templateId is required"}, r)
		return
	}
	if !a.requireBlueprintAccess(w, r, req.TemplateID, ActionRead) {
		return
	}

	auth := AuthFromContext(r.Context())
	result, err := blueprintsmodule.CloneTemplateToExam(r.Context(), a.db, blueprintsmodule.CloneBlueprintInput{TenantID: tenantID, ExamID: examID, TemplateID: req.TemplateID, Replace: req.Replace, UserID: auth.UserID})
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "exam_not_found") {
			writeErrorJSON(w, http.StatusNotFound, "not_found", "Exam not found", r)
			return
		}
		if strings.Contains(msg, "exam_not_draft") {
			writeErrorJSON(w, http.StatusConflict, "invalid_state", "Cannot apply blueprint to a non-draft exam", r)
			return
		}
		if strings.Contains(msg, "blueprint_exists") {
			writeErrorJSON(w, http.StatusConflict, "blueprint_exists", "Exam already has a blueprint. Pass replace=true to overwrite.", r)
			return
		}
		if strings.Contains(msg, "template_not_found") {
			writeErrorJSON(w, http.StatusNotFound, "not_found", "Template not found", r)
			return
		}
		a.logger.Error("clone blueprint failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "clone_failed", "Could not apply blueprint", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "exam_blueprints.cloned", "exam_blueprint", result.BlueprintID, r)
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":         result.BlueprintID,
		"status":     "cloned",
		"examId":     examID,
		"templateId": req.TemplateID,
		"replaced":   result.Replaced,
	})
}
func (a *App) handleExportExamBlueprintToTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	var req struct {
		Title        string `json:"title"`
		Description  string `json:"description"`
		SubjectCode  string `json:"subjectCode"`
		GradeOrPhase string `json:"gradeOrPhase"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		writeValidationError(w, map[string]string{"title": "title is required"}, r)
		return
	}

	// Resolve source exam_blueprint and inherit curriculum + type +
	// strictness. If the exam has no blueprint, refuse with a hint.
	var (
		srcID                                             string
		curriculumID, blueprintType, srcSubject, srcGrade string
		strictCoverage                                    bool
	)
	err := a.db.QueryRowContext(r.Context(), `
		SELECT id::text, curriculum_id::text, blueprint_type,
		       COALESCE(subject_code, ''), COALESCE(grade_or_phase, ''),
		       strict_coverage
		  FROM exam_blueprints
		 WHERE exam_id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&srcID, &curriculumID, &blueprintType, &srcSubject, &srcGrade, &strictCoverage)
	if err != nil {
		writeErrorJSON(w, http.StatusConflict, "no_blueprint",
			"Exam does not have a blueprint to export. Apply or build one first.", r)
		return
	}

	// Caller-supplied subject/grade override the inherited values.
	if s := strings.TrimSpace(req.SubjectCode); s != "" {
		srcSubject = s
	}
	if g := strings.TrimSpace(req.GradeOrPhase); g != "" {
		srcGrade = g
	}

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "export_failed",
			"Could not start transaction", r)
		return
	}
	defer tx.Rollback()

	auth := AuthFromContext(r.Context())
	var newTemplateID string
	if err := tx.QueryRowContext(r.Context(), `
		INSERT INTO blueprint_templates (
		    tenant_id, owner_user_id, title, description,
		    curriculum_id, subject_code, grade_or_phase, blueprint_type,
		    strict_coverage, status, version
		) VALUES ($1, $2, $3, NULLIF($4,''),
		          $5, NULLIF($6,''), NULLIF($7,''), $8,
		          $9, 'draft', 1)
		RETURNING id::text`,
		tenantID, auth.UserID, req.Title, strings.TrimSpace(req.Description),
		curriculumID, srcSubject, srcGrade, blueprintType,
		strictCoverage,
	).Scan(&newTemplateID); err != nil {
		a.logger.Error("export blueprint template insert failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "export_failed",
			"Could not create destination template", r)
		return
	}

	// Mirror exam_blueprint_slots into blueprint_template_slots. Same
	// columns minus the FK direction. Position and all Merdeka metadata
	// are preserved so the template ordering/content matches the exam.
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO blueprint_template_slots (
		    template_id, position,
		    competency_id, competency_code, competency_description,
		    materi, indikator, cognitive_level, difficulty,
		    question_type, points, stimulus_id,
		    cp_element_id, capaian_pembelajaran, elemen_cp,
		    tujuan_pembelajaran, materi_pokok, kelas,
		    semester, indikator_soal
		)
		SELECT $1, position,
		       competency_id, competency_code, competency_description,
		       materi, indikator, cognitive_level, difficulty,
		       question_type, points, stimulus_id,
		       cp_element_id, capaian_pembelajaran, elemen_cp,
		       tujuan_pembelajaran, materi_pokok, kelas,
		       semester, indikator_soal
		  FROM exam_blueprint_slots
		 WHERE exam_blueprint_id = $2
		 ORDER BY position`,
		newTemplateID, srcID,
	); err != nil {
		a.logger.Error("export blueprint template slots failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "export_failed",
			"Could not snapshot slots into template", r)
		return
	}

	if err := tx.Commit(); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "export_failed",
			"Could not commit export", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.exported_from_exam", "blueprint_template", newTemplateID, r)
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":     newTemplateID,
		"status": "draft",
	})
}
