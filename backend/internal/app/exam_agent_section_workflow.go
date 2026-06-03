package app

import (
	"context"
	"encoding/json"
	"fmt"

	examagent "morfoschools/backend/internal/agents/exam"
)

type agentCreateExamSectionArgs = examagent.CreateSectionArgs

func (a *App) validateAgentCreateExamSectionArgs(ctx context.Context, tenantID, userID string, args agentCreateExamSectionArgs) map[string]string {
	return examagent.ValidateCreateSectionArgs(ctx, tenantID, userID, args, a.agentCanWriteExam)
}

func (a *App) buildAgentCreateExamSectionPreview(ctx context.Context, tenantID string, args agentCreateExamSectionArgs) string {
	return examagent.BuildCreateSectionPreview(ctx, a.db, tenantID, args)
}

func (a *App) agentCanWriteExam(ctx context.Context, tenantID, userID, examID string) bool {
	auth := &AuthContext{EffectiveTenantID: &tenantID, UserID: userID}
	access, err := a.resolveExamAccess(ctx, tenantID, auth, examID)
	return err == nil && access.CanWrite
}

func (a *App) executeAgentCreateExamSection(ctx context.Context, tenantID, userID string, raw json.RawMessage) (agentWorkflowResult, error) {
	var args agentCreateExamSectionArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return agentWorkflowResult{}, err
	}
	result, err := examagent.ExecuteCreateSection(ctx, a.db, tenantID, userID, args, a.agentCanWriteExam)
	if err != nil {
		return agentWorkflowResult{}, err
	}
	return agentWorkflowResult{Workflow: agentWorkflowCreateExamSection, Data: map[string]any{
		"examId":      result.ExamID,
		"sectionId":   result.SectionID,
		"title":       result.Title,
		"status":      "created",
		"redirectUrl": fmt.Sprintf("/app/exams/%s", result.ExamID),
	}}, nil
}
