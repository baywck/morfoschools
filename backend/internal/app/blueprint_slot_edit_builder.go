package app

import (
	"context"
	"encoding/json"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
)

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
	beforeJSON, _ := json.Marshal(before)
	prompt := orchestrator.BlueprintSlotEditPrompt()
	user := orchestrator.BlueprintSlotEditUserContext(slotID, string(beforeJSON), instruction)
	content, err := a.callBlueprintSlotEditLLMJSON(ctx, provider, prompt, user)
	if err != nil {
		return slotPayload{}, err
	}
	parsed, parseErr := blueprint.ParseSlotEditPayload(content)
	if parseErr == nil {
		return fromDomainSlotPayload(parsed), nil
	}
	repaired, repairErr := a.callBlueprintSlotEditLLMJSON(ctx, provider, orchestrator.BlueprintSlotEditRepairPrompt(prompt), orchestrator.BlueprintSlotEditRepairUserContext(content))
	if repairErr == nil {
		parsed, parseErr = blueprint.ParseSlotEditPayload(repaired)
		if parseErr == nil {
			return fromDomainSlotPayload(parsed), nil
		}
	}
	a.logger.Error("blueprint slot edit parse failed", "content", content, "error", parseErr, "repairError", repairErr)
	return slotPayload{}, parseErr
}

func (a *App) callBlueprintSlotEditLLMJSON(ctx context.Context, provider resolvedAIProvider, prompt, userMessage string) (string, error) {
	resp, err := a.callLLMWithProviderOptions(ctx, provider, []llmMessage{{Role: "system", Content: prompt}, {Role: "user", Content: userMessage}}, 0.2, 6000, orchestrator.SlotEditResponseFormatOption())
	if err != nil {
		return "", err
	}
	if len(resp.Choices) == 0 {
		return "", orchestrator.EmptySlotEditResponseError()
	}
	content := orchestrator.ExtractSlotEditJSONContent(resp.Choices[0].Message.Content)
	if content == "" {
		return "", orchestrator.EmptySlotEditContentError()
	}
	return content, nil
}
