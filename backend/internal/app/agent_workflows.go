package app

import (
	"context"
	"encoding/json"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	examsmodule "morfoschools/backend/internal/modules/exams"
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

func (a *App) executeAgentWorkflow(ctx context.Context, tenantID, userID string, workflow orchestrator.Workflow, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	switch workflow {
	case orchestrator.WorkflowCreateExam, orchestrator.WorkflowEditExam, orchestrator.WorkflowCreateExamSection:
		result, handled, err := examsmodule.ExecuteAgentWorkflow(ctx, agentExamWorkflowExecutor{app: a}, tenantID, userID, workflow, args)
		if handled || err != nil {
			return result, err
		}
	case orchestrator.WorkflowCreateBlueprintSlots, orchestrator.WorkflowEditBlueprintSlot, orchestrator.WorkflowEditBlueprintSlots:
		result, handled, err := blueprintsmodule.ExecuteAgentWorkflow(ctx, a.blueprintAgentWorkflowService(), tenantID, userID, workflow, args)
		if handled || err != nil {
			return result, err
		}
	default:
		return orchestrator.WorkflowResult{}, orchestrator.UnsupportedWorkflowError(workflow)
	}
	return orchestrator.WorkflowResult{}, orchestrator.UnsupportedWorkflowError(workflow)
}
