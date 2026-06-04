package exams

import (
	"context"
	"encoding/json"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
)

type AgentWorkflowExecutor interface {
	ExecuteAgentCreateExam(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error)
	ExecuteAgentEditExam(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error)
	ExecuteAgentCreateExamSection(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error)
}

func ExecuteAgentWorkflow(ctx context.Context, executor AgentWorkflowExecutor, tenantID, userID string, workflow orchestrator.Workflow, args json.RawMessage) (orchestrator.WorkflowResult, bool, error) {
	switch workflow {
	case orchestrator.WorkflowCreateExam:
		result, err := executor.ExecuteAgentCreateExam(ctx, tenantID, userID, args)
		return result, true, err
	case orchestrator.WorkflowEditExam:
		result, err := executor.ExecuteAgentEditExam(ctx, tenantID, userID, args)
		return result, true, err
	case orchestrator.WorkflowCreateExamSection:
		result, err := executor.ExecuteAgentCreateExamSection(ctx, tenantID, userID, args)
		return result, true, err
	default:
		return orchestrator.WorkflowResult{}, false, nil
	}
}
