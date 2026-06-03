package exams

import (
	"context"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	agentruntime "morfoschools/backend/internal/agents/runtime"
	subjectsmodule "morfoschools/backend/internal/modules/subjects"
)

type AgentFallbackIntentInput struct {
	TenantID  string
	SessionID string
	Message   string
}

type AgentFallbackIntentArgs struct {
	ExamType     string
	UsesKisiKisi bool
	GradeLevel   string
	SubjectName  string
	Title        string
}

type AgentFallbackIntentResult struct {
	Intent       string
	Workflow     string
	ExamType     string
	UsesKisiKisi bool
	GradeLevel   string
	SubjectName  string
	Title        string
	Args         AgentFallbackIntentArgs
}

func BuildAgentFallbackCreateExamIntent(ctx context.Context, messages agentruntime.RowQueryer, subjects subjectsmodule.Queryer, input AgentFallbackIntentInput) (AgentFallbackIntentResult, bool) {
	recent, err := agentruntime.LoadRecentPlainContext(ctx, messages, input.SessionID, 6)
	if err != nil {
		recent = ""
	}
	subject, err := subjectsmodule.InferSubjectName(ctx, subjects, input.TenantID, orchestrator.FallbackContext(input.Message, recent))
	if err != nil {
		subject = ""
	}
	fallback, ok := orchestrator.BuildFallbackCreateExam(orchestrator.FallbackCreateExamInput{Message: input.Message, RecentContext: recent, SubjectName: subject})
	if !ok {
		return AgentFallbackIntentResult{}, false
	}
	args := AgentFallbackIntentArgs{ExamType: fallback.ExamType, UsesKisiKisi: fallback.UsesKisiKisi, GradeLevel: fallback.GradeLevel, SubjectName: fallback.SubjectName, Title: fallback.Title}
	return AgentFallbackIntentResult{
		Intent:       fallback.Intent,
		Workflow:     fallback.Workflow,
		ExamType:     fallback.ExamType,
		UsesKisiKisi: fallback.UsesKisiKisi,
		GradeLevel:   fallback.GradeLevel,
		SubjectName:  fallback.SubjectName,
		Title:        fallback.Title,
		Args:         args,
	}, true
}
