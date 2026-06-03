package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
)

type agentTurnClassification = orchestrator.TurnClassification

func (a *App) classifyAgentTurn(ctx context.Context, tenantID, userID string, roles []string, sessionID string, req aiChatRequest) (agentTurnClassification, error) {
	prompt := a.agentTurnClassifierPrompt(ctx, tenantID, sessionID, req)
	provider, err := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, Roles: roles, EffectiveTenantID: &tenantID}, tenantID)
	if err != nil {
		return agentTurnClassification{}, err
	}
	extra := map[string]any{"response_format": map[string]string{"type": "json_object"}}
	resp, err := a.callLLMWithProviderOptions(ctx, provider, []llmMessage{{Role: "system", Content: prompt}, {Role: "user", Content: req.Message}}, 0.1, 900, extra)
	if err != nil {
		return agentTurnClassification{}, err
	}
	if len(resp.Choices) == 0 {
		return agentTurnClassification{}, fmt.Errorf("empty classifier response")
	}
	content := orchestrator.ExtractJSONObject(resp.Choices[0].Message.Content)
	var out agentTurnClassification
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		return agentTurnClassification{}, err
	}
	return orchestrator.NormalizeTurnClassification(out), nil
}

func (a *App) agentTurnClassifierPrompt(ctx context.Context, tenantID, sessionID string, req aiChatRequest) string {
	input := orchestrator.ClassifierPromptInput{
		Route:            req.Shadow.Route,
		ActiveEntities:   req.Shadow.ActiveEntities,
		AgentContextPack: orchestrator.MustJSON(a.buildAgentContextPack(ctx, tenantID, sessionID, req.Shadow.ActiveEntities, req.Message)),
	}
	if examID := strings.TrimSpace(req.Shadow.ActiveEntities["examId"]); examID != "" {
		ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
		if err == nil {
			input.ExamSubjectName = ctxResp.SubjectName
			input.ExamGradeLevel = ctxResp.GradeLevel
			input.ExamPhase = ctxResp.Phase
			input.ExamCurriculumStatus = ctxResp.Status
		}
	}
	return orchestrator.BuildTurnClassifierPrompt(input)
}
