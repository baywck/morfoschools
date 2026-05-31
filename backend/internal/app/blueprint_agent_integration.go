package app

import (
	"net/http"
	"strings"

	blueprint "morfoschools/backend/internal/app/agents/blueprint"
)

func (a *App) tryHandleBlueprintAgentDiscussion(w http.ResponseWriter, r *http.Request, tenantID, userID string, roles []string, sessionID string, req aiChatRequest) bool {
	examID := strings.TrimSpace(req.Shadow.ActiveEntities["examId"])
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
	if mode == blueprint.ModeEditProposal || mode == blueprint.ModeConfirm {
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
	outActions := make([]agentSuggestedAction, 0, len(actions))
	for _, action := range actions {
		outActions = append(outActions, agentSuggestedAction{ID: action.ID, Label: action.Label, Type: action.Type, Message: action.Message})
	}
	_, _ = a.db.ExecContext(r.Context(), `UPDATE agent_proposals SET status='expired' WHERE session_id=$1 AND status='pending'`, sessionID)
	_, _ = a.db.ExecContext(r.Context(), `INSERT INTO ai_messages (session_id, role, content, tokens_used) VALUES ($1, 'assistant', $2, $3)`, sessionID, content, resp.Tokens)
	_, _ = a.db.ExecContext(r.Context(), `UPDATE ai_sessions SET message_count = message_count + 2, last_active_at = now() WHERE id=$1`, sessionID)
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
