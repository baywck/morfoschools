package app

import (
	"context"
	"encoding/json"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
)

type agentExamWorkflowExecutor struct {
	app *App
}

func (e agentExamWorkflowExecutor) ExecuteAgentCreateExam(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	return e.app.executeAgentCreateExam(ctx, tenantID, userID, args)
}

func (e agentExamWorkflowExecutor) ExecuteAgentEditExam(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	return e.app.executeAgentEditExam(ctx, tenantID, userID, args)
}

func (e agentExamWorkflowExecutor) ExecuteAgentCreateExamSection(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	return e.app.executeAgentCreateExamSection(ctx, tenantID, userID, args)
}
