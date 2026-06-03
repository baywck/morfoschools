package app

import (
	"context"
	"encoding/json"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

func (a *App) executeAgentWorkflow(ctx context.Context, tenantID, userID string, workflow orchestrator.Workflow, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	switch workflow {
	case orchestrator.WorkflowCreateExam:
		return a.executeAgentCreateExam(ctx, tenantID, userID, args)
	case orchestrator.WorkflowEditExam:
		return a.executeAgentEditExam(ctx, tenantID, userID, args)
	case orchestrator.WorkflowCreateExamSection:
		return a.executeAgentCreateExamSection(ctx, tenantID, userID, args)
	case orchestrator.WorkflowCreateBlueprintSlots:
		createArgs, err := blueprintsmodule.DecodeAgentCreateBlueprintSlotsArgs(args)
		if err != nil {
			return orchestrator.WorkflowResult{}, err
		}
		blueprintID, created, err := a.blueprintAgentWorkflowService().ExecuteCreateBlueprintSlots(ctx, tenantID, userID, createArgs)
		if err != nil {
			return orchestrator.WorkflowResult{}, err
		}
		return orchestrator.NewCreateBlueprintSlotsResult(createArgs.ExamID, blueprintID, created), nil
	case orchestrator.WorkflowEditBlueprintSlot:
		editArgs, err := blueprintsmodule.DecodeAgentEditBlueprintSlotArgs(args)
		if err != nil {
			return orchestrator.WorkflowResult{}, err
		}
		result, err := a.blueprintAgentWorkflowService().ExecuteEditBlueprintSlot(ctx, tenantID, userID, editArgs)
		if err != nil {
			return orchestrator.WorkflowResult{}, err
		}
		return orchestrator.NewEditBlueprintSlotResult(result.SlotID, result.ExamID, result.Status), nil
	case orchestrator.WorkflowEditBlueprintSlots:
		editArgs, err := blueprintsmodule.DecodeAgentEditBlueprintSlotsArgs(args)
		if err != nil {
			return orchestrator.WorkflowResult{}, err
		}
		result, err := a.blueprintAgentWorkflowService().ExecuteEditBlueprintSlots(ctx, tenantID, userID, editArgs.Items)
		if err != nil {
			return orchestrator.WorkflowResult{}, err
		}
		return orchestrator.NewEditBlueprintSlotsResult(result.ExamID, result.UpdatedSlots), nil
	default:
		return orchestrator.WorkflowResult{}, orchestrator.UnsupportedWorkflowError(workflow)
	}
}
