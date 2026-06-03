package app

import (
	"context"
	"encoding/json"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"

	agentruntime "morfoschools/backend/internal/agents/runtime"
	subjectsmodule "morfoschools/backend/internal/modules/subjects"
)

func (a *App) fallbackCreateExamIntent(ctx context.Context, tenantID, sessionID, message string) (agentIntentResponse, bool) {
	recent := a.agentRecentPlainContext(ctx, sessionID)
	subject := a.inferAgentSubjectName(ctx, tenantID, orchestrator.FallbackContext(message, recent))
	fallback, ok := orchestrator.BuildFallbackCreateExam(orchestrator.FallbackCreateExamInput{Message: message, RecentContext: recent, SubjectName: subject})
	if !ok {
		return agentIntentResponse{}, false
	}
	args := agentCreateExamArgs{ExamType: fallback.ExamType, UsesKisiKisi: fallback.UsesKisiKisi, SubjectName: fallback.SubjectName, Title: fallback.Title}
	if fallback.GradeLevel != "" {
		grade := fallback.GradeLevel
		args.GradeLevel = &grade
	}
	raw := orchestrator.MustJSONBytes(args)
	intentName, workflowName := orchestrator.CreateExamWorkflowNames()
	return agentIntentResponse{Intent: intentName, Workflow: workflowName, Args: raw}, true
}

func (a *App) agentRecentPlainContext(ctx context.Context, sessionID string) string {
	if sessionID == "" {
		return ""
	}
	parts, err := agentruntime.LoadRecentMessageContents(ctx, a.db, sessionID, 6)
	if err != nil {
		return ""
	}
	return orchestrator.RecentPlainContext(parts)
}

func (a *App) inferAgentSubjectName(ctx context.Context, tenantID, lower string) string {
	names, err := subjectsmodule.ListSubjectNamesByLength(ctx, a.db, tenantID)
	if err != nil {
		return ""
	}
	return orchestrator.MatchSubjectName(lower, names)
}
