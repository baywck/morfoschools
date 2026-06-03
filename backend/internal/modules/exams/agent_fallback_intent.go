package exams

import (
	"context"
	"encoding/json"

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
	ExamType     string  `json:"examType"`
	UsesKisiKisi bool    `json:"usesKisiKisi"`
	GradeLevel   *string `json:"gradeLevel,omitempty"`
	SubjectName  string  `json:"subjectName"`
	Title        string  `json:"title"`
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
	RawArgs      json.RawMessage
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
	args := AgentFallbackIntentArgs{ExamType: fallback.ExamType, UsesKisiKisi: fallback.UsesKisiKisi, SubjectName: fallback.SubjectName, Title: fallback.Title}
	if fallback.GradeLevel != "" {
		grade := fallback.GradeLevel
		args.GradeLevel = &grade
	}
	return AgentFallbackIntentResult{
		Intent:       fallback.Intent,
		Workflow:     fallback.Workflow,
		ExamType:     fallback.ExamType,
		UsesKisiKisi: fallback.UsesKisiKisi,
		GradeLevel:   fallback.GradeLevel,
		SubjectName:  fallback.SubjectName,
		Title:        fallback.Title,
		Args:         args,
		RawArgs:      orchestrator.MustJSONBytes(args),
	}, true
}
