package app

import (
	"context"
	"encoding/json"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	"morfoschools/backend/internal/platform/textutil"
)

func (a *App) buildDeterministicBlueprintSlotRepair(ctx context.Context, tenantID, examID, instruction string, before slotPayload) (slotPayload, bool) {
	if !orchestrator.ShouldDeterministicCPRepair(instruction, before.CapaianPembelajaran, before.ElemenCP) {
		return slotPayload{}, false
	}
	ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
	if err != nil {
		return slotPayload{}, false
	}
	cp := blueprint.CPForElement(orchestrator.BlueprintCurriculumFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(ctxResp)), *before.ElemenCP)
	if !orchestrator.HasTextPtr(&cp) {
		return slotPayload{}, false
	}
	after := before
	after.CapaianPembelajaran = textutil.StringPtrIfNotEmpty(cp)
	return after, true
}

func (a *App) repairBlueprintSlotEditPayload(ctx context.Context, tenantID, examID string, payload slotPayload) slotPayload {
	if !orchestrator.HasTextPtr(payload.ElemenCP) {
		return payload
	}
	ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
	if err != nil {
		return payload
	}
	wanted := orchestrator.NormalizeLookupKey(*payload.ElemenCP)
	for _, el := range ctxResp.Elements {
		if orchestrator.NormalizeLookupKey(el.Name) == wanted {
			name := orchestrator.TrimmedValue(el.Name)
			payload.ElemenCP = &name
			if orchestrator.TrimmedValue(el.Content) != "" {
				content := orchestrator.TrimmedValue(el.Content)
				payload.CapaianPembelajaran = &content
			}
			return payload
		}
	}
	return payload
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
	parsed, parseErr := parseBlueprintSlotEditPayload(content)
	if parseErr == nil {
		return parsed, nil
	}
	repaired, repairErr := a.callBlueprintSlotEditLLMJSON(ctx, provider, orchestrator.BlueprintSlotEditRepairPrompt(prompt), orchestrator.BlueprintSlotEditRepairUserContext(content))
	if repairErr == nil {
		parsed, parseErr = parseBlueprintSlotEditPayload(repaired)
		if parseErr == nil {
			return parsed, nil
		}
	}
	a.logger.Error("blueprint slot edit parse failed", "content", content, "error", parseErr, "repairError", repairErr)
	return slotPayload{}, parseErr
}

func parseBlueprintSlotEditPayload(content string) (slotPayload, error) {
	var wrapped struct {
		Slot *slotPayload `json:"slot"`
	}
	if err := json.Unmarshal([]byte(content), &wrapped); err == nil && wrapped.Slot != nil && slotPayloadHasEditableValue(*wrapped.Slot) {
		return *wrapped.Slot, nil
	}
	var flat slotPayload
	if err := json.Unmarshal([]byte(content), &flat); err != nil {
		return slotPayload{}, err
	}
	return flat, nil
}

func slotPayloadHasEditableValue(p slotPayload) bool {
	return orchestrator.HasAnySlotValue(p.CapaianPembelajaran, p.ElemenCP, p.TujuanPembelajaran, p.MateriPokok, p.Kelas, p.Semester, p.CognitiveLevel, p.Difficulty, p.IndikatorSoal, p.QuestionType, p.Points)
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
