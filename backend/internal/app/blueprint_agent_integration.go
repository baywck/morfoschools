package app

import (
	"net/http"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	agentruntime "morfoschools/backend/internal/agents/runtime"
)

func (a *App) tryHandleBlueprintAgentDiscussion(w http.ResponseWriter, r *http.Request, tenantID, userID string, roles []string, sessionID string, req aiChatRequest) bool {
	examID := orchestrator.ActiveExamID(req.Shadow.ActiveEntities)
	bpReq := blueprint.Request{
		TenantID:  tenantID,
		UserID:    userID,
		SessionID: sessionID,
		ExamID:    examID,
		Route:     req.Shadow.Route,
		Message:   req.Message,
		Shadow: blueprint.ShadowContext{
			Route:          req.Shadow.Route,
			ActiveEntities: req.Shadow.ActiveEntities,
		},
	}
	if !blueprint.CanHandle(bpReq) {
		return false
	}
	mode := blueprint.Classify(bpReq)
	if mode == blueprint.ModeConfirm {
		return false
	}
	agent := blueprint.New(blueprint.Deps{
		Policy: blueprint.DefaultPolicy,
		Store:  blueprintAgentStoreAdapter{app: a},
		LLM:    blueprintAgentLLMAdapter{app: a, tenantID: tenantID, userID: userID, roles: roles},
	})
	resp, err := agent.Handle(r.Context(), bpReq)
	if err != nil {
		a.logger.Error("blueprint agent failed", "error", err)
		writeErrorJSON(w, http.StatusBadGateway, "ai_error", "AI service unavailable", r)
		return true
	}
	content, actions := blueprint.ExtractStructuredSuggestedActions(resp.Message.Content, blueprint.DefaultPolicy)
	sources := make([]orchestrator.SuggestedActionSource, 0, len(actions))
	for _, action := range actions {
		sources = append(sources, orchestrator.SuggestedActionSource{ID: action.ID, Label: action.Label, Type: action.Type, Message: action.Message})
	}
	outActions := orchestrator.SuggestedActionsFromSource(sources)
	_ = agentruntime.ExpirePendingBySession(r.Context(), a.db, sessionID)
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, resp.Tokens)
	_ = agentruntime.TouchSessionForTurn(r.Context(), a.db, sessionID)
	response := map[string]any{
		"message":          map[string]string{"role": "assistant", "content": content},
		"sessionId":        sessionID,
		"tokens":           resp.Tokens,
		"suggestedActions": outActions,
	}
	if resp.Proposal != nil && resp.Proposal.ProposalID != "" {
		response["proposalId"] = resp.Proposal.ProposalID
		response["proposal"] = resp.Proposal
	}
	writeJSON(w, http.StatusOK, response)
	return true
}
