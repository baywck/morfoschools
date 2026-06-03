package app

import (
	"context"

	examsmodule "morfoschools/backend/internal/modules/exams"
)

func (a *App) buildFallbackCreateExamIntent(ctx context.Context, tenantID, sessionID, message string) (agentIntentResponse, bool) {
	fallback, ok := examsmodule.BuildAgentFallbackCreateExamIntent(ctx, a.db, a.db, examsmodule.AgentFallbackIntentInput{TenantID: tenantID, SessionID: sessionID, Message: message})
	if !ok {
		return agentIntentResponse{}, false
	}
	return agentIntentResponse{Intent: fallback.Intent, Workflow: fallback.Workflow, Args: fallback.RawArgs}, true
}
