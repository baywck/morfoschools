package app

import (
	"context"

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

func (a *App) callBlueprintSlotEditLLMJSON(ctx context.Context, provider resolvedAIProvider, prompt, userMessage string) (string, error) {
	resp, err := a.callLLMWithProviderOptions(ctx, provider, []llmMessage{{Role: "system", Content: prompt}, {Role: "user", Content: userMessage}}, 0.2, 6000, blueprint.SlotEditResponseFormatOption())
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
