package app

import (
	"context"
	"net/http"
	"strings"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
	"morfoschools/backend/internal/platform/httpx"
)

// Blueprint Templates — reusable kisi-kisi structures per ADR-0010.
//
// Templates live in a tenant-wide library and are cloned (snapshot)
// into individual exams via clone_blueprint_to_exam. Templates support
// the full ownership + collaborator model from ADR-0009.
//
// Lifecycle:
//   draft     — under construction
//   published — frozen for use; can still be cloned but not edited
//                without bumping `version` (advisory)
//   archived  — hidden from new selections but retained for audit and
//                so already-cloned exam blueprints keep their lineage

func (a *App) registerBlueprintTemplateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/blueprint-templates", a.handleListBlueprintTemplates)
	mux.HandleFunc("POST /api/v1/blueprint-templates", a.handleCreateBlueprintTemplate)
	mux.HandleFunc("GET /api/v1/blueprint-templates/{id}", a.handleGetBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}", a.handleUpdateBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/publish", a.handlePublishBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/unpublish", a.handleUnpublishBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/archive", a.handleArchiveBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/restore", a.handleRestoreBlueprintTemplate)
	mux.HandleFunc("DELETE /api/v1/blueprint-templates/{id}", a.handleHardDeleteBlueprintTemplate)
}

type blueprintTemplateRow = blueprintsmodule.TemplateRow

// handleCloneBlueprintToExam implements:
//
//	POST /api/v1/exams/{id}/blueprint/clone
//	Body: { "templateId": "uuid", "replace": false }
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
	writeJSON(w, http.StatusCreated, map[string]any{"id": result.BlueprintID, "status": "cloned", "examId": examID, "templateId": req.TemplateID, "replaced": result.Replaced})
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
	writeJSON(w, http.StatusCreated, map[string]any{"id": newTemplateID, "status": "draft"})
}

func (a *App) handleListBlueprintTemplates(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	search := httpx.QueryString(r, "search", "")
	status := httpx.QueryString(r, "status", "")
	curriculum := httpx.QueryString(r, "curriculum", "merdeka")
	bptype := httpx.QueryString(r, "type", "")

	filter := blueprintsmodule.TemplateListFilter{Search: search, Status: status, Curriculum: curriculum, Type: bptype, Limit: p.PageSize, Offset: p.Offset}
	total, err := blueprintsmodule.CountBlueprintTemplates(r.Context(), a.db, tenantID, filter)
	if err != nil {
		a.logger.Error("count blueprint templates failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load blueprint templates", r)
		return
	}
	out, err := blueprintsmodule.ListBlueprintTemplates(r.Context(), a.db, tenantID, filter)
	if err != nil {
		a.logger.Error("list blueprint templates failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load blueprint templates", r)
		return
	}
	ids := make([]string, 0, len(out))
	for _, t := range out {
		ids = append(ids, t.ID)
	}

	// Compute canAccess in batch (per ADR-0009 list-response contract)
	auth := AuthFromContext(r.Context())
	access := a.canAccessBlueprintReadBatch(r.Context(), tenantID, auth, ids)
	for i := range out {
		out[i].CanAccess = access[out[i].ID]
	}

	writeJSON(w, http.StatusOK, httpx.NewPaginatedResponse(out, p, total))
}

// canAccessBlueprintReadBatch is the equivalent of the exam/course
// helpers, scoped to blueprint_templates. No subject fallback.
func (a *App) canAccessBlueprintReadBatch(
	ctx context.Context, tenantID string, auth *AuthContext, templateIDs []string,
) map[string]bool {
	out := make(map[string]bool, len(templateIDs))
	if len(templateIDs) == 0 || auth == nil || auth.UserID == "" {
		return out
	}
	if isTenantAdmin(auth) {
		for _, id := range templateIDs {
			out[id] = true
		}
		return out
	}
	access, err := blueprintsmodule.AccessibleTemplateIDs(ctx, a.db, tenantID, auth.UserID, templateIDs)
	if err != nil {
		a.logger.Error("canAccessBlueprintReadBatch query failed", "error", err)
		return out
	}
	return access
}

func (a *App) handleGetBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	id := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, id, ActionRead) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	t, err := blueprintsmodule.LoadBlueprintTemplate(r.Context(), a.db, tenantID, id)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Blueprint template not found", r)
		return
	}
	t.CanAccess = true // already verified by requireBlueprintAccess
	writeJSON(w, http.StatusOK, t)
}

func (a *App) handleCreateBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	var req struct {
		Title          string `json:"title"`
		Description    string `json:"description"`
		CurriculumCode string `json:"curriculumCode"` // Merdeka-only in current product flow.
		SubjectCode    string `json:"subjectCode"`
		GradeOrPhase   string `json:"gradeOrPhase"`
		BlueprintType  string `json:"blueprintType"` // kept as reguler for Merdeka kisi-kisi
		StrictCoverage *bool  `json:"strictCoverage"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	req.CurriculumCode = "merdeka"
	req.BlueprintType = "reguler"

	fields := map[string]string{}
	if req.Title == "" {
		fields["title"] = "Title is required"
	}
	for key, message := range tenancymodule.ValidateTenantPhaseValue(r.Context(), func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, "gradeOrPhase", req.GradeOrPhase) {
		fields[key] = message
	}
	// Blueprints are now finalized around Kurikulum Merdeka only.
	// Older K13/AKM rows remain readable in the database for compatibility,
	// but new templates always use merdeka + reguler.
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}

	strict := false
	if req.StrictCoverage != nil {
		strict = *req.StrictCoverage
	}

	auth := AuthFromContext(r.Context())
	id, err := blueprintsmodule.CreateBlueprintTemplate(r.Context(), a.db, blueprintsmodule.CreateTemplateInput{TenantID: tenantID, OwnerUserID: auth.UserID, Title: req.Title, Description: req.Description, CurriculumCode: req.CurriculumCode, SubjectCode: req.SubjectCode, GradeOrPhase: req.GradeOrPhase, BlueprintType: req.BlueprintType, StrictCoverage: strict})
	if err != nil {
		a.logger.Error("create blueprint template failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed",
			"Could not create blueprint template", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.create", "blueprint_template", id, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "status": "draft"})
}

func (a *App) handleUpdateBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	id := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, id, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	var req struct {
		Title          *string `json:"title"`
		Description    *string `json:"description"`
		SubjectCode    *string `json:"subjectCode"`
		GradeOrPhase   *string `json:"gradeOrPhase"`
		StrictCoverage *bool   `json:"strictCoverage"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if req.GradeOrPhase != nil {
		if fields := tenancymodule.ValidateTenantPhaseValue(r.Context(), func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
			return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
		}, tenantID, "gradeOrPhase", *req.GradeOrPhase); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return
		}
	}
	updated, err := blueprintsmodule.UpdateBlueprintTemplate(r.Context(), a.db, blueprintsmodule.UpdateTemplateInput{TemplateID: id, TenantID: tenantID, Title: req.Title, Description: req.Description, SubjectCode: req.SubjectCode, GradeOrPhase: req.GradeOrPhase, StrictCoverage: req.StrictCoverage})
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed",
			"Could not update blueprint template", r)
		return
	}
	if !updated {
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "no_change"})
		return
	}
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.update", "blueprint_template", id, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "updated"})
}

func (a *App) handlePublishBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	a.transitionBlueprintTemplate(w, r, "published",
		"draft", "Template is not in draft status", "publish")
}

// handleUnpublishBlueprintTemplate returns a published template back
// to draft so its slots / metadata can be edited again. Per user
// feedback (Phase 9.10): once published, downstream changes are
// disallowed by the standards UI; teachers still need to fix typos
// or refine indikator. Reverting to draft is allowed only when the
// template is currently published — archived templates must be
// restored first. Existing exam_blueprints already cloned from this
// template are unaffected (they are independent snapshots).
func (a *App) handleUnpublishBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	a.transitionBlueprintTemplate(w, r, "draft",
		"published", "Template is not in published status", "unpublish")
}

func (a *App) handleArchiveBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	a.transitionBlueprintTemplate(w, r, "archived",
		"", "", "archive")
}

func (a *App) handleRestoreBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	a.transitionBlueprintTemplate(w, r, "draft",
		"archived", "Template is not archived", "restore")
}

func (a *App) handleHardDeleteBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	id := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, id, ActionDelete) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	deleted, err := blueprintsmodule.DeleteBlueprintTemplate(r.Context(), a.db, tenantID, id)
	if err != nil {
		a.logger.Error("hard delete blueprint template failed", "error", err, "templateId", id)
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed", "Could not permanently delete blueprint", r)
		return
	}
	if !deleted {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Template not found", r)
		return
	}
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.hard_delete", "blueprint_template", id, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "deleted"})
}

// transitionBlueprintTemplate is a small DRY helper for status-change
// endpoints. When `requiredFrom` is empty, any current status is accepted.
func (a *App) transitionBlueprintTemplate(
	w http.ResponseWriter, r *http.Request,
	to, requiredFrom, conflictMsg, action string,
) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	id := r.PathValue("id")
	// archive/publish are delete-class; restore is write-class. Use
	// ActionDelete for archive/publish so only owner+admin can do it,
	// matching the exam pattern.
	wantedAction := ActionDelete
	if action == "restore" {
		wantedAction = ActionWrite
	}
	if !a.requireBlueprintAccess(w, r, id, wantedAction) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	updated, err := blueprintsmodule.TransitionBlueprintTemplate(r.Context(), a.db, tenantID, id, to, requiredFrom)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, action+"_failed",
			"Could not "+action+" template", r)
		return
	}
	if !updated {
		if conflictMsg != "" {
			writeErrorJSON(w, http.StatusConflict, "invalid_state", conflictMsg, r)
		} else {
			writeErrorJSON(w, http.StatusNotFound, "not_found", "Template not found", r)
		}
		return
	}
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates."+action, "blueprint_template", id, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": to})
}
