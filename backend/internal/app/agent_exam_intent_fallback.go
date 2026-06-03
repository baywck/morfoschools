package app

import (
	"context"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	examsmodule "morfoschools/backend/internal/modules/exams"
)

func (a *App) fallbackCreateExamIntent(ctx context.Context, tenantID, sessionID, message string) (agentIntentResponse, bool) {
	fallback, ok := examsmodule.BuildAgentFallbackCreateExamIntent(ctx, a.db, a.db, examsmodule.AgentFallbackIntentInput{TenantID: tenantID, SessionID: sessionID, Message: message})
	if !ok {
		return agentIntentResponse{}, false
	}
	args := agentCreateExamArgs{ExamType: fallback.Args.ExamType, UsesKisiKisi: fallback.Args.UsesKisiKisi, SubjectName: fallback.Args.SubjectName, Title: fallback.Args.Title}
	if fallback.Args.GradeLevel != "" {
		grade := fallback.Args.GradeLevel
		args.GradeLevel = &grade
	}
	raw := orchestrator.MustJSONBytes(args)
	return agentIntentResponse{Intent: fallback.Intent, Workflow: fallback.Workflow, Args: raw}, true
}
