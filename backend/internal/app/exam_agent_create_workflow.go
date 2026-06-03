package app

import (
	"context"
	"encoding/json"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"

	examagent "morfoschools/backend/internal/agents/exam"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

type agentCreateExamArgs = examagent.CreateArgs

func (a *App) validateAgentCreateExamArgs(ctx context.Context, tenantID string, args agentCreateExamArgs) map[string]string {
	return examagent.ValidateCreateArgs(ctx, a.db, tenantID, args, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	})
}

func validAgentExamType(v string) bool {
	return examagent.ValidExamType(v)
}

func (a *App) buildAgentCreateExamPreview(args agentCreateExamArgs) string {
	return examagent.BuildCreatePreview(args)
}

func (a *App) executeAgentCreateExam(ctx context.Context, tenantID, userID string, raw json.RawMessage) (orchestrator.WorkflowResult, error) {
	var args agentCreateExamArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	created, err := examagent.ExecuteCreate(ctx, a.db, a.db, tenantID, userID, args)
	if err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	return orchestrator.WorkflowResult{Workflow: orchestrator.WorkflowCreateExam, Data: map[string]any{
		"examId":           created.ExamID,
		"defaultSectionId": created.DefaultSectionID,
		"blueprintId":      created.BlueprintID,
		"usesKisiKisi":     created.UsesKisiKisi,
		"status":           "draft",
		"redirectUrl":      "/app/exams/" + created.ExamID,
	}}, nil
}
