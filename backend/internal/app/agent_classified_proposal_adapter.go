package app

import "net/http"

func (a *App) createAgentProposalFromClassifiedIntent(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID string, req aiChatRequest, classification agentTurnClassification) bool {
	intent := agentIntentResponse{Intent: classification.Workflow, Workflow: classification.Workflow, Args: classification.Args}
	return a.createAgentProposalFromIntentResponse(w, r, tenantID, userID, sessionID, req, intent)
}
