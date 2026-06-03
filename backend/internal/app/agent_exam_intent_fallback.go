package app

import (
	"context"
	"encoding/json"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	"strings"

	agentruntime "morfoschools/backend/internal/agents/runtime"
	subjectsmodule "morfoschools/backend/internal/modules/subjects"
)

func (a *App) fallbackCreateExamIntent(ctx context.Context, tenantID, sessionID, message string) (agentIntentResponse, bool) {
	subject := a.inferAgentSubjectName(ctx, tenantID, strings.ToLower(strings.TrimSpace(message+"\n"+a.agentRecentPlainContext(ctx, sessionID))))
	fallback, ok := orchestrator.BuildFallbackCreateExam(orchestrator.FallbackCreateExamInput{Message: message, RecentContext: a.agentRecentPlainContext(ctx, sessionID), SubjectName: subject})
	if !ok {
		return agentIntentResponse{}, false
	}
	args := agentCreateExamArgs{ExamType: fallback.ExamType, UsesKisiKisi: fallback.UsesKisiKisi, SubjectName: fallback.SubjectName, Title: fallback.Title}
	if fallback.GradeLevel != "" {
		grade := fallback.GradeLevel
		args.GradeLevel = &grade
	}
	raw, _ := json.Marshal(args)
	return agentIntentResponse{Intent: string(orchestrator.WorkflowCreateExam), Workflow: string(orchestrator.WorkflowCreateExam), Args: raw}, true
}

func (a *App) agentRecentPlainContext(ctx context.Context, sessionID string) string {
	if sessionID == "" {
		return ""
	}
	parts, err := agentruntime.LoadRecentMessageContents(ctx, a.db, sessionID, 6)
	if err != nil {
		return ""
	}
	return strings.Join(parts, "\n")
}

func (a *App) inferAgentSubjectName(ctx context.Context, tenantID, lower string) string {
	names, err := subjectsmodule.ListSubjectNamesByLength(ctx, a.db, tenantID)
	if err != nil {
		return ""
	}
	for _, name := range names {
		if strings.Contains(lower, strings.ToLower(name)) {
			return name
		}
	}
	return ""
}
