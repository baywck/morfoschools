package app

import (
	"encoding/json"
	"net/http"
	"strings"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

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
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.Instruction) == "" {
		writeValidationError(w, map[string]string{"instruction": "Instruksi perubahan wajib diisi"}, r)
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
	merged := fromDomainSlotPayload(blueprintdomain.MergeSlotPayload(toDomainSlotPayload(before), toDomainSlotPayload(after)))
	merged = a.repairBlueprintSlotEditPayload(r.Context(), tenantID, examID, merged)
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(merged)); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}
	diff := orchestrator.BuildSlotEditDiff(slotPayloadComparableInputFromApp(before), slotPayloadComparableInputFromApp(merged))
	if len(diff) == 0 {
		writeValidationError(w, map[string]string{"instruction": "AI tidak menghasilkan perubahan bermakna. Coba instruksi lebih spesifik (mis. sebutkan field dan target perubahan)."}, r)
		return
	}
	warnings := blueprintsmodule.BlueprintSlotEditWarnings(r.Context(), a.db, slotID)
	args := agentEditBlueprintSlotArgs{SlotID: slotID, Instruction: req.Instruction, Before: before, After: merged}
	raw, _ := json.Marshal(args)
	preview := blueprint.RenderSlotEditPreview(orchestrator.BlueprintDiffsFromSlotEditDiff(diff), warnings)
	proposalID, err := a.createAgentProposal(r, tenantID, auth.UserID, "", orchestrator.WorkflowEditBlueprintSlot, raw, preview)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "proposal_failed", "Could not create proposal", r)
		return
	}
	writeJSON(w, http.StatusOK, blueprintSlotAIEditResponse{ProposalID: proposalID, Workflow: orchestrator.WorkflowEditBlueprintSlot, Before: before, After: merged, Diff: diff, Warnings: warnings, Preview: preview})
}
