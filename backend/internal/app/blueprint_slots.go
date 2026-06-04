package app

import (
	"context"
	"database/sql"
	"errors"
	blueprint "morfoschools/backend/internal/agents/blueprint"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	questionsdomain "morfoschools/backend/internal/domain/questions"
	"morfoschools/backend/internal/platform/ai"
	"morfoschools/backend/internal/platform/httpx"
	"net/http"
	"strconv"
	"strings"

	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

// From blueprint_slots_create_types.go

type agentCreateBlueprintSlotsArgs struct {
	ExamID      string                               `json:"examId"`
	Topic       string                               `json:"topic,omitempty"`
	Slots       []questionsdomain.BlueprintSlotDraft `json:"slots"`
	Warnings    []string                             `json:"warnings,omitempty"`
	CPStatus    string                               `json:"cpStatus,omitempty"`
	CPSource    string                               `json:"cpSource,omitempty"`
	Confirmable bool                                 `json:"confirmable"`
}

// From blueprint_slot_edit_types.go

type agentEditBlueprintSlotArgs struct {
	SlotID      string      `json:"slotId"`
	Instruction string      `json:"instruction,omitempty"`
	Before      slotPayload `json:"before"`
	After       slotPayload `json:"after"`
}

type blueprintSlotAIEditResponse struct {
	ProposalID string                      `json:"proposalId"`
	Workflow   orchestrator.Workflow       `json:"workflow"`
	Before     slotPayload                 `json:"before"`
	After      slotPayload                 `json:"after"`
	Diff       []orchestrator.SlotEditDiff `json:"diff"`
	Warnings   []string                    `json:"warnings,omitempty"`
	Preview    string                      `json:"preview"`
}

// Blueprint slots — the structural definition of an assessment unit.
// Per ADR-0010, slots exist in two parallel tables:
//
//   blueprint_template_slots — owned by a blueprint_template (library)
//   exam_blueprint_slots     — cloned snapshot owned by exam_blueprints
//
// Mutation patterns differ:
//   - Template slots are edited in the library before any clone
//   - Exam slots can be edited only while the exam_blueprint is 'draft'
//     (locked once the parent exam is published)
//
// Both share the same field shape (competency, level, difficulty, type,
// points, AKM dimensions, optional stimulus_id), so we share validation
// and SET-clause assembly. The parent table is supplied at the handler
// boundary.

func (a *App) registerBlueprintSlotRoutes(mux *http.ServeMux) {
	// Template slots
	mux.HandleFunc("GET /api/v1/blueprint-templates/{id}/slots", a.handleListTemplateSlots)
	mux.HandleFunc("POST /api/v1/blueprint-templates/{id}/slots", a.handleCreateTemplateSlot)
	mux.HandleFunc("POST /api/v1/blueprint-templates/{id}/slots/bulk", a.handleBulkAddTemplateSlots)
	mux.HandleFunc("PATCH /api/v1/blueprint-template-slots/{slotId}", a.handleUpdateTemplateSlot)
	mux.HandleFunc("DELETE /api/v1/blueprint-template-slots/{slotId}", a.handleDeleteTemplateSlot)

	// Exam blueprint slots (mutate the cloned snapshot inside an exam)
	mux.HandleFunc("GET /api/v1/exams/{id}/blueprint", a.handleGetExamBlueprint)
	mux.HandleFunc("GET /api/v1/exams/{id}/blueprint/slots", a.handleListExamBlueprintSlots)
	mux.HandleFunc("GET /api/v1/exams/{id}/slots-with-questions", a.handleListSlotsWithQuestions)
	mux.HandleFunc("POST /api/v1/exams/{id}/blueprint/slots", a.handleCreateExamBlueprintSlot)
	mux.HandleFunc("PATCH /api/v1/exam-blueprint-slots/{slotId}", a.handleUpdateExamBlueprintSlot)
	mux.HandleFunc("DELETE /api/v1/exam-blueprint-slots/{slotId}", a.handleDeleteExamBlueprintSlot)
	mux.HandleFunc("PATCH /api/v1/exam-blueprint-slots/{slotId}/assign-question", a.handleAssignQuestionToSlot)
}

func slotPayloadComparableInputFromApp(p slotPayload) orchestrator.SlotPayloadComparableInput {
	return orchestrator.SlotPayloadComparableInputFromPointers(p.CapaianPembelajaran, p.ElemenCP, p.TujuanPembelajaran, p.MateriPokok, p.CognitiveLevel, p.Difficulty, p.IndikatorSoal, p.QuestionType)
}

type slotPayload struct {
	Position              *int     `json:"position,omitempty"`
	CompetencyID          *string  `json:"competencyId,omitempty"`
	CompetencyCode        *string  `json:"competencyCode,omitempty"`
	CompetencyDescription *string  `json:"competencyDescription,omitempty"`
	Materi                *string  `json:"materi,omitempty"`
	Indikator             *string  `json:"indikator,omitempty"`
	CognitiveLevel        *string  `json:"cognitiveLevel,omitempty"`
	Difficulty            *string  `json:"difficulty,omitempty"`
	QuestionType          *string  `json:"questionType,omitempty"`
	Points                *float64 `json:"points,omitempty"`
	StimulusID            *string  `json:"stimulusId,omitempty"`
	CPElementID           *string  `json:"cpElementId,omitempty"`
	CapaianPembelajaran   *string  `json:"capaianPembelajaran,omitempty"`
	ElemenCP              *string  `json:"elemenCp,omitempty"`
	TujuanPembelajaran    *string  `json:"tujuanPembelajaran,omitempty"`
	MateriPokok           *string  `json:"materiPokok,omitempty"`
	Kelas                 *string  `json:"kelas,omitempty"`
	Semester              *string  `json:"semester,omitempty"`
	IndikatorSoal         *string  `json:"indikatorSoal,omitempty"`
}

// validateSlot returns a (fields, ok) tuple for slot payloads.
func validateSlot(p slotPayload, isCreate bool) map[string]string {
	_ = isCreate // reserved for create-only checks
	return blueprintsdomain.ValidateMerdekaSlotPayload(toDomainSlotPayload(p))
}

func toDomainSlotPayload(p slotPayload) blueprintsdomain.SlotPayload {
	return blueprintsdomain.SlotPayload{
		Position: p.Position, CompetencyID: p.CompetencyID, CompetencyCode: p.CompetencyCode,
		CompetencyDescription: p.CompetencyDescription, Materi: p.Materi, Indikator: p.Indikator,
		CognitiveLevel: p.CognitiveLevel, Difficulty: p.Difficulty, QuestionType: p.QuestionType, Points: p.Points,
		StimulusID: p.StimulusID, CPElementID: p.CPElementID, CapaianPembelajaran: p.CapaianPembelajaran,
		ElemenCP: p.ElemenCP, TujuanPembelajaran: p.TujuanPembelajaran, MateriPokok: p.MateriPokok,
		Kelas: p.Kelas, Semester: p.Semester, IndikatorSoal: p.IndikatorSoal,
	}
}

func fromDomainSlotPayload(p blueprintsdomain.SlotPayload) slotPayload {
	return slotPayload{
		Position: p.Position, CompetencyID: p.CompetencyID, CompetencyCode: p.CompetencyCode,
		CompetencyDescription: p.CompetencyDescription, Materi: p.Materi, Indikator: p.Indikator,
		CognitiveLevel: p.CognitiveLevel, Difficulty: p.Difficulty, QuestionType: p.QuestionType, Points: p.Points,
		StimulusID: p.StimulusID, CPElementID: p.CPElementID, CapaianPembelajaran: p.CapaianPembelajaran,
		ElemenCP: p.ElemenCP, TujuanPembelajaran: p.TujuanPembelajaran, MateriPokok: p.MateriPokok,
		Kelas: p.Kelas, Semester: p.Semester, IndikatorSoal: p.IndikatorSoal,
	}
}

// =========================================================================
// Template slot handlers
// =========================================================================

func (a *App) handleListTemplateSlots(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	templateID := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, templateID, ActionRead) {
		return
	}
	out, err := blueprintsmodule.ListTemplateSlots(r.Context(), a.db, templateID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load slots", r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (a *App) handleCreateTemplateSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	templateID := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, templateID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	var p slotPayload
	if err := readJSON(r, &p); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(p)); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	pos := orchestrator.DefaultInt(p.Position, blueprintsmodule.NextSlotPosition(r.Context(), a.db, "blueprint_template_slots", "template_id", templateID))
	id, err := blueprintsmodule.InsertSlot(r.Context(), a.db, "blueprint_template_slots", "template_id", templateID, pos, toDomainSlotPayload(p))
	if err != nil {
		a.logger.Error("create template slot failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed",
			"Could not create slot", r)
		return
	}

	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "blueprint_templates", "blueprint_template_slots",
		"template_id", templateID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.slot_added", "blueprint_template_slot", id, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "position": pos})
}

func (a *App) handleBulkAddTemplateSlots(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	templateID := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, templateID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	var req struct {
		Slots []slotPayload `json:"slots"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if len(req.Slots) == 0 {
		writeValidationError(w, map[string]string{"slots": "At least one slot is required"}, r)
		return
	}
	if len(req.Slots) > 200 {
		writeValidationError(w, map[string]string{"slots": "Maximum 200 slots per bulk request"}, r)
		return
	}

	// Validate every payload first so we don't leave a half-inserted set.
	for i, p := range req.Slots {
		if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
			return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
		}, tenantID, toDomainSlotPayload(p)); len(errs) > 0 {
			fields := map[string]string{"slots": "Invalid slot at index " + strconv.Itoa(i) + ": see field errors"}
			for k, v := range errs {
				fields["slots."+strconv.Itoa(i)+"."+k] = v
			}
			writeValidationError(w, fields, r)
			return
		}
	}

	domainSlots := make([]blueprintsdomain.SlotPayload, 0, len(req.Slots))
	for _, p := range req.Slots {
		domainSlots = append(domainSlots, toDomainSlotPayload(p))
	}
	result, err := blueprintsmodule.BulkInsertSlots(r.Context(), a.db, blueprintsmodule.BulkInsertSlotsInput{Table: "blueprint_template_slots", ParentCol: "template_id", ParentID: templateID, Slots: domainSlots})
	if err != nil {
		a.logger.Error("bulk slot insert failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not insert slots", r)
		return
	}
	ids := result.IDs

	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "blueprint_templates", "blueprint_template_slots",
		"template_id", templateID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.slots_bulk_added", "blueprint_template", templateID, r)
	writeJSON(w, http.StatusCreated, map[string]any{"ids": ids, "count": len(ids)})
}

func (a *App) handleUpdateTemplateSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")

	// Resolve parent template + tenant for access check
	parent, err := blueprintsmodule.ResolveTemplateSlotParent(r.Context(), a.db, slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	if !a.requireBlueprintAccess(w, r, parent.TemplateID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	var p slotPayload
	if err := readJSON(r, &p); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	currentPayload, err := blueprintsmodule.LoadSlotPayload(r.Context(), a.db, "blueprint_template_slots", slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	current := fromDomainSlotPayload(currentPayload)
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, parent.TenantID, blueprintsdomain.MergeSlotPayload(toDomainSlotPayload(current), toDomainSlotPayload(p))); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	updated, err := blueprintsmodule.UpdateSlot(r.Context(), a.db, "blueprint_template_slots", slotID, toDomainSlotPayload(p))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed",
			"Could not update slot", r)
		return
	}
	if !updated {
		writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "no_change"})
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "blueprint_templates", "blueprint_template_slots",
		"template_id", parent.TemplateID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &parent.TenantID, auth.UserID,
		"blueprint_templates.slot_updated", "blueprint_template_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "updated"})
}

func (a *App) handleDeleteTemplateSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")

	parent, err := blueprintsmodule.ResolveTemplateSlotParent(r.Context(), a.db, slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	if !a.requireBlueprintAccess(w, r, parent.TemplateID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	if err := blueprintsmodule.DeleteTemplateSlot(r.Context(), a.db, slotID); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed",
			"Could not delete slot", r)
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "blueprint_templates", "blueprint_template_slots",
		"template_id", parent.TemplateID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &parent.TenantID, auth.UserID,
		"blueprint_templates.slot_deleted", "blueprint_template_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "deleted"})
}

// handleListSlotsWithQuestions powers the slot-first canvas (ADR-0012).
// Returns every slot for an exam plus the linked question's content +
// type + points + stimulus/group summaries, ordered by slot position.
// Questions that have no blueprint binding are returned in the
// `unlinked` array so the canvas can render an "Unlinked Questions"
// section at the bottom.
//
// Response also carries the blueprint header (curriculum, blueprint
// type) so the frontend can render AKM-aware labels without a separate
// blueprint fetch.
//
// Response shape:
//
//	{
//	  "blueprintType": "reguler" | null,
//	  "slots": [{ slot fields..., question: {...} | null }],
//	  "unlinked": [{ id, content, questionType, points, sortOrder,
//	                 stimulus?, group? }],
//	  "coverage": { filled, total }
//	}
func (a *App) handleListSlotsWithQuestions(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:read") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	result, err := blueprintsmodule.ListSlotsWithQuestions(r.Context(), a.db, examID, tenantID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load slots with questions", r)
		return
	}
	resp := map[string]any{
		"slots":    result.Slots,
		"unlinked": result.Unlinked,
		"coverage": map[string]int{
			"filled": result.Filled,
			"total":  len(result.Slots),
		},
	}
	if result.SourceTemplateID != nil {
		resp["sourceTemplateId"] = *result.SourceTemplateID
	}
	writeJSON(w, http.StatusOK, resp)
}

// =========================================================================
// Exam blueprint slot handlers
// =========================================================================

func (a *App) handleGetExamBlueprint(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	bp, err := blueprintsmodule.LoadExamBlueprint(r.Context(), a.db, examID, tenantID)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusOK, map[string]any{"blueprint": nil})
		return
	}
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load exam blueprint", r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"blueprint": bp})
}

func (a *App) handleListExamBlueprintSlots(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}

	out, err := blueprintsmodule.ListExamBlueprintSlots(r.Context(), a.db, examID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load slots", r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (a *App) handleCreateExamBlueprintSlot(w http.ResponseWriter, r *http.Request) {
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

	ref, err := blueprintsmodule.ResolveExamBlueprint(r.Context(), a.db, examID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found",
			"Exam has no blueprint. Create or clone one first.", r)
		return
	}
	if ref.Status == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state",
			"Blueprint is locked (parent exam is published)", r)
		return
	}

	var p slotPayload
	if err := readJSON(r, &p); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(p)); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}
	pos := orchestrator.DefaultInt(p.Position, blueprintsmodule.NextSlotPosition(r.Context(), a.db, "exam_blueprint_slots", "exam_blueprint_id", ref.BlueprintID))
	id, err := blueprintsmodule.InsertSlot(r.Context(), a.db, "exam_blueprint_slots", "exam_blueprint_id", ref.BlueprintID, pos, toDomainSlotPayload(p))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed",
			"Could not create slot", r)
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "exam_blueprints", "exam_blueprint_slots",
		"exam_blueprint_id", ref.BlueprintID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"exam_blueprints.slot_added", "exam_blueprint_slot", id, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "position": pos})
}

func (a *App) handleUpdateExamBlueprintSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")
	examID, blueprintID, blueprintStatus, tenantID, ok := a.resolveExamSlotParent(w, r, slotID)
	if !ok {
		return
	}
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	if blueprintStatus == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state",
			"Blueprint is locked (parent exam is published)", r)
		return
	}

	var p slotPayload
	if err := readJSON(r, &p); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	currentPayload, err := blueprintsmodule.LoadSlotPayload(r.Context(), a.db, "exam_blueprint_slots", slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	current := fromDomainSlotPayload(currentPayload)
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, blueprintsdomain.MergeSlotPayload(toDomainSlotPayload(current), toDomainSlotPayload(p))); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}
	updated, err := blueprintsmodule.UpdateSlot(r.Context(), a.db, "exam_blueprint_slots", slotID, toDomainSlotPayload(p))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed",
			"Could not update slot", r)
		return
	}
	if !updated {
		writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "no_change"})
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "exam_blueprints", "exam_blueprint_slots",
		"exam_blueprint_id", blueprintID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"exam_blueprints.slot_updated", "exam_blueprint_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "updated"})
}

func (a *App) handleDeleteExamBlueprintSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")
	examID, blueprintID, blueprintStatus, tenantID, ok := a.resolveExamSlotParent(w, r, slotID)
	if !ok {
		return
	}
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	if blueprintStatus == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state",
			"Blueprint is locked", r)
		return
	}
	if err := blueprintsmodule.DeleteExamBlueprintSlot(r.Context(), a.db, slotID); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed",
			"Could not delete slot", r)
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "exam_blueprints", "exam_blueprint_slots",
		"exam_blueprint_id", blueprintID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"exam_blueprints.slot_deleted", "exam_blueprint_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "deleted"})
}

// handleAssignQuestionToSlot atomically links a question to a slot,
// unlinking any prior question from the same slot. Per ADR-0010 atomic
// slot-question swap.
//
// Body: { "questionId": "uuid" | null }
//   - questionId provided → unlink any existing question on this slot,
//     then link the new question. Both must belong to the same exam.
//   - questionId null → just clear the link.
func (a *App) handleAssignQuestionToSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")
	examID, _, blueprintStatus, tenantID, ok := a.resolveExamSlotParent(w, r, slotID)
	if !ok {
		return
	}
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	if blueprintStatus == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state",
			"Blueprint is locked", r)
		return
	}

	var req struct {
		QuestionID *string `json:"questionId"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}

	if err := blueprintsmodule.AssignQuestionToSlotTransaction(r.Context(), a.db, examID, slotID, req.QuestionID); err != nil {
		switch {
		case errors.Is(err, blueprintsmodule.ErrQuestionNotFound):
			writeErrorJSON(w, http.StatusNotFound, "not_found", "Question not found", r)
		case errors.Is(err, blueprintsmodule.ErrQuestionDifferentExam):
			writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Question belongs to a different exam", r)
		default:
			writeErrorJSON(w, http.StatusInternalServerError, "assign_failed", "Could not assign question to slot", r)
		}
		return
	}
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"exam_blueprints.slot_assigned", "exam_blueprint_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{
		"slotId":     slotID,
		"questionId": req.QuestionID,
		"status":     "assigned",
	})
}

// resolveExamSlotParent returns (examID, blueprintID, blueprintStatus,
// tenantID, ok) for an exam_blueprint_slot lookup. Writes the response
// and returns ok=false on error.
func (a *App) resolveExamSlotParent(
	w http.ResponseWriter, r *http.Request, slotID string,
) (examID, blueprintID, blueprintStatus, tenantID string, ok bool) {
	parent, err := blueprintsmodule.ResolveExamSlotParent(r.Context(), a.db, slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return "", "", "", "", false
	}
	return parent.ExamID, parent.BlueprintID, parent.BlueprintStatus, parent.TenantID, true
}

func (a *App) registerBlueprintSlotAIRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/exam-blueprint-slots/{slotId}/ai-edit", a.handleAIEditExamBlueprintSlot)
}

func (a *App) handleAIEditExamBlueprintSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	slotID := r.PathValue("slotId")
	examID, _, blueprintStatus, tenantID, ok := a.resolveExamSlotParent(w, r, slotID)
	if !ok {
		return
	}
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if blueprintStatus == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state", "Blueprint is locked", r)
		return
	}
	var req struct {
		Instruction string `json:"instruction"`
	}
	if err := readJSON(r, &req); err != nil || orchestrator.TrimmedValue(req.Instruction) == "" {
		writeValidationError(w, orchestrator.MissingInstructionFields(), r)
		return
	}
	beforePayload, err := blueprintsmodule.LoadSlotPayload(r.Context(), a.db, "exam_blueprint_slots", slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	before := fromDomainSlotPayload(beforePayload)
	after, handled := a.buildDeterministicBlueprintSlotRepair(r.Context(), tenantID, examID, req.Instruction, before)
	if !handled {
		after, err = a.generateBlueprintSlotEditDraft(r.Context(), tenantID, auth.UserID, slotID, req.Instruction, before)
	}
	if err != nil {
		a.logger.Error("AI blueprint slot edit failed", "error", err)
		writeErrorJSON(w, http.StatusBadGateway, "ai_error", "AI belum bisa membuat perubahan slot. Coba instruksi yang lebih spesifik.", r)
		return
	}
	merged := fromDomainSlotPayload(blueprintsdomain.MergeSlotPayload(toDomainSlotPayload(before), toDomainSlotPayload(after)))
	merged = a.repairBlueprintSlotEditPayload(r.Context(), tenantID, examID, merged)
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(merged)); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}
	diff := orchestrator.BuildSlotEditDiff(slotPayloadComparableInputFromApp(before), slotPayloadComparableInputFromApp(merged))
	if len(diff) == 0 {
		writeValidationError(w, orchestrator.NoMeaningfulSlotChangeFields(), r)
		return
	}
	warnings := blueprintsmodule.BlueprintSlotEditWarnings(r.Context(), a.db, slotID)
	args := agentEditBlueprintSlotArgs{SlotID: slotID, Instruction: req.Instruction, Before: before, After: merged}
	raw := orchestrator.MustJSONBytes(args)
	preview := blueprint.RenderSlotEditPreview(orchestrator.BlueprintDiffsFromSlotEditDiff(diff), warnings)
	proposalID, err := a.createAgentProposal(r, tenantID, auth.UserID, "", orchestrator.WorkflowEditBlueprintSlot, raw, preview)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "proposal_failed", "Could not create proposal", r)
		return
	}
	writeJSON(w, http.StatusOK, blueprintSlotAIEditResponse{ProposalID: proposalID, Workflow: orchestrator.WorkflowEditBlueprintSlot, Before: before, After: merged, Diff: diff, Warnings: warnings, Preview: preview})
}

func (a *App) buildDeterministicBlueprintSlotRepair(ctx context.Context, tenantID, examID, instruction string, before slotPayload) (slotPayload, bool) {
	if !orchestrator.ShouldDeterministicCPRepair(instruction, before.CapaianPembelajaran, before.ElemenCP) {
		return slotPayload{}, false
	}
	ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
	if err != nil {
		return slotPayload{}, false
	}
	after, ok := blueprint.BuildDeterministicCPRepair(instruction, toDomainSlotPayload(before), orchestrator.BlueprintCurriculumFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(ctxResp)))
	return fromDomainSlotPayload(after), ok
}

func (a *App) repairBlueprintSlotEditPayload(ctx context.Context, tenantID, examID string, payload slotPayload) slotPayload {
	if !orchestrator.HasTextPtr(payload.ElemenCP) {
		return payload
	}
	ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
	if err != nil {
		return payload
	}
	return fromDomainSlotPayload(blueprint.RepairSlotEditPayload(toDomainSlotPayload(payload), orchestrator.BlueprintCurriculumFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(ctxResp)).Elements))
}

func (a *App) generateBlueprintSlotEditDraft(ctx context.Context, tenantID, userID, slotID, instruction string, before slotPayload) (slotPayload, error) {
	provider, err := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, EffectiveTenantID: &tenantID}, tenantID)
	if err != nil {
		return slotPayload{}, err
	}
	result, err := blueprint.GenerateSlotEditDraft(ctx, blueprint.GenerateSlotEditDraftInput{SlotID: slotID, Instruction: instruction, Before: toDomainSlotPayload(before)}, func(ctx context.Context, prompt, userMessage string) (string, error) {
		return a.callBlueprintSlotEditLLMJSON(ctx, provider, prompt, userMessage)
	})
	if err != nil {
		if result.ParseError != nil {
			a.logger.Error("blueprint slot edit parse failed", "content", result.Content, "error", result.ParseError, "repairError", result.RepairError)
		}
		return slotPayload{}, err
	}
	return fromDomainSlotPayload(result.Payload), nil
}

func (a *App) callBlueprintSlotEditLLMJSON(ctx context.Context, provider ai.Provider, prompt, userMessage string) (string, error) {
	resp, err := a.callLLMWithProviderOptions(ctx, provider, []ai.Message{{Role: "system", Content: prompt}, {Role: "user", Content: userMessage}}, 0.2, 6000, blueprint.SlotEditResponseFormatOption())
	if err != nil {
		return "", err
	}
	if len(resp.Choices) == 0 {
		return "", blueprint.EmptySlotEditResponseError()
	}
	content := blueprint.ExtractSlotEditJSONContent(resp.Choices[0].Message.Content)
	if content == "" {
		return "", blueprint.EmptySlotEditContentError()
	}
	return content, nil
}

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
