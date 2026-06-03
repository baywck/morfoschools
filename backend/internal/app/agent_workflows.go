package app

import (
	"context"
	"encoding/json"
	"fmt"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

type agentWorkflow string

const (
	agentWorkflowCreateExam           agentWorkflow = "create_exam"
	agentWorkflowEditExam             agentWorkflow = "edit_exam"
	agentWorkflowCreateExamSection    agentWorkflow = "create_exam_section"
	agentWorkflowCreateBlueprintSlots agentWorkflow = "create_blueprint_slots"
	agentWorkflowEditBlueprintSlot    agentWorkflow = "edit_blueprint_slot"
	agentWorkflowEditBlueprintSlots   agentWorkflow = "edit_blueprint_slots"
)

type agentWorkflowResult struct {
	Workflow agentWorkflow  `json:"workflow"`
	Data     map[string]any `json:"data"`
}

func (a *App) executeAgentWorkflow(ctx context.Context, tenantID, userID string, workflow agentWorkflow, args json.RawMessage) (agentWorkflowResult, error) {
	switch workflow {
	case agentWorkflowCreateExam:
		return a.executeAgentCreateExam(ctx, tenantID, userID, args)
	case agentWorkflowEditExam:
		return a.executeAgentEditExam(ctx, tenantID, userID, args)
	case agentWorkflowCreateExamSection:
		return a.executeAgentCreateExamSection(ctx, tenantID, userID, args)
	case agentWorkflowCreateBlueprintSlots:
		var createArgs agentCreateBlueprintSlotsArgs
		if err := json.Unmarshal(args, &createArgs); err != nil {
			return agentWorkflowResult{}, err
		}
		blueprintID, created, err := a.blueprintAgentWorkflowService().ExecuteCreateBlueprintSlots(ctx, tenantID, userID, toBlueprintModuleCreateSlotsArgs(createArgs))
		if err != nil {
			return agentWorkflowResult{}, err
		}
		return agentWorkflowResult{Workflow: agentWorkflowCreateBlueprintSlots, Data: map[string]any{"examId": createArgs.ExamID, "blueprintId": blueprintID, "createdSlots": created}}, nil
	case agentWorkflowEditBlueprintSlot:
		var editArgs agentEditBlueprintSlotArgs
		if err := json.Unmarshal(args, &editArgs); err != nil {
			return agentWorkflowResult{}, err
		}
		result, err := a.blueprintAgentWorkflowService().ExecuteEditBlueprintSlot(ctx, tenantID, userID, toBlueprintModuleEditSlotArgs(editArgs))
		if err != nil {
			return agentWorkflowResult{}, err
		}
		return agentWorkflowResult{Workflow: agentWorkflowEditBlueprintSlot, Data: map[string]any{"slotId": result.SlotID, "examId": result.ExamID, "status": result.Status}}, nil
	case agentWorkflowEditBlueprintSlots:
		var editArgs agentEditBlueprintSlotsArgs
		if err := json.Unmarshal(args, &editArgs); err != nil {
			return agentWorkflowResult{}, err
		}
		items := make([]blueprintsmodule.AgentEditBlueprintSlotArgs, 0, len(editArgs.Items))
		for _, item := range editArgs.Items {
			items = append(items, toBlueprintModuleEditSlotArgs(item))
		}
		result, err := a.blueprintAgentWorkflowService().ExecuteEditBlueprintSlots(ctx, tenantID, userID, items)
		if err != nil {
			return agentWorkflowResult{}, err
		}
		return agentWorkflowResult{Workflow: agentWorkflowEditBlueprintSlots, Data: map[string]any{"examId": result.ExamID, "updatedSlots": result.UpdatedSlots}}, nil
	default:
		return agentWorkflowResult{}, fmt.Errorf("unsupported agent workflow: %s", workflow)
	}
}
