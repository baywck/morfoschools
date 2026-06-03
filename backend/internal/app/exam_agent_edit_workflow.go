package app

import (
	"context"
	"encoding/json"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"

	examagent "morfoschools/backend/internal/agents/exam"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

type agentEditExamArgs = examagent.EditArgs

func (a *App) validateAgentEditExamArgs(ctx context.Context, tenantID, userID string, args agentEditExamArgs) map[string]string {
	return examagent.ValidateEditArgs(ctx, a.db, tenantID, userID, args, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	})
}

func agentEditExamHasChanges(args agentEditExamArgs) bool {
	return examagent.EditHasChanges(args)
}

func (a *App) buildAgentEditExamPreview(ctx context.Context, tenantID string, args agentEditExamArgs) string {
	return examagent.BuildEditPreview(ctx, a.db, tenantID, args)
}

func (a *App) executeAgentEditExam(ctx context.Context, tenantID, userID string, raw json.RawMessage) (orchestrator.WorkflowResult, error) {
	var args agentEditExamArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	result, err := examagent.ExecuteEdit(ctx, a.db, a.db, tenantID, userID, args)
	if err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	return orchestrator.WorkflowResult{Workflow: orchestrator.WorkflowEditExam, Data: map[string]any{"examId": result.ExamID, "status": "updated", "blueprintId": result.BlueprintID}}, nil
}
