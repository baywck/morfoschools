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
		switch blueprintsmodule.ClassifyCloneBlueprintError(err) {
		case blueprintsmodule.CloneBlueprintErrorExamNotFound:
			writeErrorJSON(w, http.StatusNotFound, "not_found", "Exam not found", r)
		case blueprintsmodule.CloneBlueprintErrorExamNotDraft:
			writeErrorJSON(w, http.StatusConflict, "invalid_state", "Cannot apply blueprint to a non-draft exam", r)
		case blueprintsmodule.CloneBlueprintErrorBlueprintExists:
			writeErrorJSON(w, http.StatusConflict, "blueprint_exists", "Exam already has a blueprint. Pass replace=true to overwrite.", r)
		case blueprintsmodule.CloneBlueprintErrorTemplateNotFound:
			writeErrorJSON(w, http.StatusNotFound, "not_found", "Template not found", r)
		default:
			a.logger.Error("clone blueprint failed", "error", err)
			writeErrorJSON(w, http.StatusInternalServerError, "clone_failed", "Could not apply blueprint", r)
		}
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

	auth := AuthFromContext(r.Context())
	newTemplateID, err := blueprintsmodule.ExportExamBlueprintToTemplate(r.Context(), a.db, blueprintsmodule.ExportExamBlueprintToTemplateInput{TenantID: tenantID, ExamID: examID, OwnerUserID: auth.UserID, Title: req.Title, Description: req.Description, SubjectCode: req.SubjectCode, GradeOrPhase: req.GradeOrPhase})
	if err != nil {
		if blueprintsmodule.IsNoBlueprintExportError(err) {
			writeErrorJSON(w, http.StatusConflict, "no_blueprint", "Exam does not have a blueprint to export. Apply or build one first.", r)
			return
		}
		a.logger.Error("export blueprint template failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "export_failed", "Could not export blueprint template", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "blueprint_templates.exported_from_exam", "blueprint_template", newTemplateID, r)
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":     newTemplateID,
		"status": "draft",
	})
}
