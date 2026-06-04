package blueprints

import (
	"context"
	"encoding/json"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
)

type AgentWorkflowExecutor interface {
	ExecuteCreateBlueprintSlots(ctx context.Context, tenantID, userID string, args AgentCreateBlueprintSlotsArgs) (string, int, error)
	ExecuteEditBlueprintSlot(ctx context.Context, tenantID, userID string, args AgentEditBlueprintSlotArgs) (AgentEditBlueprintSlotResult, error)
	ExecuteEditBlueprintSlots(ctx context.Context, tenantID, userID string, args []AgentEditBlueprintSlotArgs) (AgentEditBlueprintSlotsResult, error)
}

func ExecuteAgentWorkflow(ctx context.Context, executor AgentWorkflowExecutor, tenantID, userID string, workflow orchestrator.Workflow, args json.RawMessage) (orchestrator.WorkflowResult, bool, error) {
	switch workflow {
	case orchestrator.WorkflowCreateBlueprintSlots:
		createArgs, err := DecodeAgentCreateBlueprintSlotsArgs(args)
		if err != nil {
			return orchestrator.WorkflowResult{}, true, err
		}
		blueprintID, created, err := executor.ExecuteCreateBlueprintSlots(ctx, tenantID, userID, createArgs)
		if err != nil {
			return orchestrator.WorkflowResult{}, true, err
		}
		return orchestrator.NewCreateBlueprintSlotsResult(createArgs.ExamID, blueprintID, created), true, nil
	case orchestrator.WorkflowEditBlueprintSlot:
		editArgs, err := DecodeAgentEditBlueprintSlotArgs(args)
		if err != nil {
			return orchestrator.WorkflowResult{}, true, err
		}
		result, err := executor.ExecuteEditBlueprintSlot(ctx, tenantID, userID, editArgs)
		if err != nil {
			return orchestrator.WorkflowResult{}, true, err
		}
		return orchestrator.NewEditBlueprintSlotResult(result.SlotID, result.ExamID, result.Status), true, nil
	case orchestrator.WorkflowEditBlueprintSlots:
		editArgs, err := DecodeAgentEditBlueprintSlotsArgs(args)
		if err != nil {
			return orchestrator.WorkflowResult{}, true, err
		}
		result, err := executor.ExecuteEditBlueprintSlots(ctx, tenantID, userID, editArgs.Items)
		if err != nil {
			return orchestrator.WorkflowResult{}, true, err
		}
		return orchestrator.NewEditBlueprintSlotsResult(result.ExamID, result.UpdatedSlots), true, nil
	default:
		return orchestrator.WorkflowResult{}, false, nil
	}
}
