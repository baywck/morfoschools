package app

import (
	"context"
	"encoding/json"
	"fmt"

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
		var createArgs agentCreateBlueprintSlotsArgs
		if err := json.Unmarshal(args, &createArgs); err != nil {
			return orchestrator.WorkflowResult{}, err
		}
		blueprintID, created, err := a.blueprintAgentWorkflowService().ExecuteCreateBlueprintSlots(ctx, tenantID, userID, toBlueprintModuleCreateSlotsArgs(createArgs))
		if err != nil {
			return orchestrator.WorkflowResult{}, err
		}
		return orchestrator.WorkflowResult{Workflow: orchestrator.WorkflowCreateBlueprintSlots, Data: map[string]any{"examId": createArgs.ExamID, "blueprintId": blueprintID, "createdSlots": created}}, nil
	case orchestrator.WorkflowEditBlueprintSlot:
		var editArgs agentEditBlueprintSlotArgs
		if err := json.Unmarshal(args, &editArgs); err != nil {
			return orchestrator.WorkflowResult{}, err
		}
		result, err := a.blueprintAgentWorkflowService().ExecuteEditBlueprintSlot(ctx, tenantID, userID, toBlueprintModuleEditSlotArgs(editArgs))
		if err != nil {
			return orchestrator.WorkflowResult{}, err
		}
		return orchestrator.WorkflowResult{Workflow: orchestrator.WorkflowEditBlueprintSlot, Data: map[string]any{"slotId": result.SlotID, "examId": result.ExamID, "status": result.Status}}, nil
	case orchestrator.WorkflowEditBlueprintSlots:
		var editArgs agentEditBlueprintSlotsArgs
		if err := json.Unmarshal(args, &editArgs); err != nil {
			return orchestrator.WorkflowResult{}, err
		}
		items := make([]blueprintsmodule.AgentEditBlueprintSlotArgs, 0, len(editArgs.Items))
		for _, item := range editArgs.Items {
			items = append(items, toBlueprintModuleEditSlotArgs(item))
		}
		result, err := a.blueprintAgentWorkflowService().ExecuteEditBlueprintSlots(ctx, tenantID, userID, items)
		if err != nil {
			return orchestrator.WorkflowResult{}, err
		}
		return orchestrator.WorkflowResult{Workflow: orchestrator.WorkflowEditBlueprintSlots, Data: map[string]any{"examId": result.ExamID, "updatedSlots": result.UpdatedSlots}}, nil
	default:
		return orchestrator.WorkflowResult{}, fmt.Errorf("unsupported agent workflow: %s", workflow)
	}
}
