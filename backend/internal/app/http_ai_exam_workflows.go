package app

import (
	"context"
	"encoding/json"
	"fmt"
	examagent "morfoschools/backend/internal/agents/exam"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	identitymodule "morfoschools/backend/internal/modules/identity"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

func (a *App) validateAgentCreateExamArgs(ctx context.Context, tenantID string, args examagent.CreateArgs) map[string]string {
	return examagent.ValidateCreateArgs(ctx, a.db, tenantID, args, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	})
}

func (a *App) buildAgentCreateExamPreview(args examagent.CreateArgs) string {
	return examagent.BuildCreatePreview(args)
}

func (a *App) executeAgentCreateExam(ctx context.Context, tenantID, userID string, raw json.RawMessage) (orchestrator.WorkflowResult, error) {
	var args examagent.CreateArgs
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

func (a *App) validateAgentEditExamArgs(ctx context.Context, tenantID, userID string, args examagent.EditArgs) map[string]string {
	return examagent.ValidateEditArgs(ctx, a.db, tenantID, userID, args, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	})
}

func (a *App) buildAgentEditExamPreview(ctx context.Context, tenantID string, args examagent.EditArgs) string {
	return examagent.BuildEditPreview(ctx, a.db, tenantID, args)
}

func (a *App) executeAgentEditExam(ctx context.Context, tenantID, userID string, raw json.RawMessage) (orchestrator.WorkflowResult, error) {
	var args examagent.EditArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	result, err := examagent.ExecuteEdit(ctx, a.db, a.db, tenantID, userID, args)
	if err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	return orchestrator.WorkflowResult{Workflow: orchestrator.WorkflowEditExam, Data: map[string]any{"examId": result.ExamID, "status": "updated", "blueprintId": result.BlueprintID}}, nil
}

func (a *App) validateAgentCreateExamSectionArgs(ctx context.Context, tenantID, userID string, args examagent.CreateSectionArgs) map[string]string {
	return examagent.ValidateCreateSectionArgs(ctx, tenantID, userID, args, a.agentCanWriteExam)
}

func (a *App) buildAgentCreateExamSectionPreview(ctx context.Context, tenantID string, args examagent.CreateSectionArgs) string {
	return examagent.BuildCreateSectionPreview(ctx, a.db, tenantID, args)
}

func (a *App) agentCanWriteExam(ctx context.Context, tenantID, userID, examID string) bool {
	roles, _, err := identitymodule.LoadRolesAndPermissions(ctx, a.db, userID, &tenantID)
	if err != nil {
		a.logger.Error("load ai exam write roles failed", "error", err, "tenantID", tenantID, "userID", userID)
		return false
	}
	auth := &AuthContext{EffectiveTenantID: &tenantID, UserID: userID, Roles: roles}
	access, err := a.resolveExamAccess(ctx, tenantID, auth, examID)
	return err == nil && access.CanWrite
}

func (a *App) executeAgentCreateExamSection(ctx context.Context, tenantID, userID string, raw json.RawMessage) (orchestrator.WorkflowResult, error) {
	var args examagent.CreateSectionArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	result, err := examagent.ExecuteCreateSection(ctx, a.db, tenantID, userID, args, a.agentCanWriteExam)
	if err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	return orchestrator.WorkflowResult{Workflow: orchestrator.WorkflowCreateExamSection, Data: map[string]any{
		"examId":      result.ExamID,
		"sectionId":   result.SectionID,
		"title":       result.Title,
		"status":      "created",
		"redirectUrl": fmt.Sprintf("/app/exams/%s", result.ExamID),
	}}, nil
}

// From blueprint_agent_workflow_service.go
