package app

import (
	"context"
	"encoding/json"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	subjectsmodule "morfoschools/backend/internal/modules/subjects"
	"morfoschools/backend/internal/platform/sqldb"
)

func (a *App) extractAgentIntent(ctx context.Context, tenantID, userID string, roles []string, sessionID string, req aiChatRequest) (agentIntentResponse, error) {
	prompt := orchestrator.BuildIntentExtractorPrompt(orchestrator.IntentExtractorPromptInput{
		SubjectsJSON:     a.agentSubjectCatalog(ctx, tenantID),
		ActiveEntities:   req.Shadow.ActiveEntities,
		AgentContextPack: orchestrator.MustJSON(a.buildAgentContextPack(ctx, tenantID, sessionID, req.Shadow.ActiveEntities, req.Message)),
	})
	messages := []llmMessage{{Role: "system", Content: prompt}, {Role: "user", Content: req.Message}}
	provider, providerErr := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, Roles: roles, EffectiveTenantID: &tenantID}, tenantID)
	if providerErr != nil {
		return agentIntentResponse{}, providerErr
	}
	resp, err := a.callLLMWithProvider(ctx, provider, messages)
	if err != nil {
		return agentIntentResponse{}, err
	}
	if len(resp.Choices) == 0 {
		return agentIntentResponse{}, orchestrator.EmptyIntentResponseError()
	}
	content := orchestrator.ExtractJSONObject(resp.Choices[0].Message.Content)
	var out agentIntentResponse
	if err := orchestrator.DecodeJSONBytes([]byte(content), &out); err != nil {
		return agentIntentResponse{}, err
	}
	if orchestrator.EmptyJSONArgsNeeded(out.Args) {
		out.Args = orchestrator.EmptyJSONArgs()
	}
	return out, nil
}

func (a *App) agentSubjectCatalog(ctx context.Context, tenantID string) string {
	rows, err := subjectsmodule.ListSubjectNames(ctx, sqldb.New(a.db), tenantID, 50)
	if err != nil {
		return orchestrator.EmptySubjectCatalogJSON()
	}
	return orchestrator.SubjectCatalogJSON(rows)
}
