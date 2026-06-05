package app

import (
	"context"
	blueprint "morfoschools/backend/internal/agents/blueprint"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
	"morfoschools/backend/internal/platform/ai"
	"net/http"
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
