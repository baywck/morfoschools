package app

import (
	"context"
	"encoding/json"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

type agentEditBlueprintSlotsArgs struct {
	Items []agentEditBlueprintSlotArgs `json:"items"`
}

func (a *App) executeAgentEditBlueprintSlots(ctx context.Context, tenantID, userID string, raw json.RawMessage) (agentWorkflowResult, error) {
	var args agentEditBlueprintSlotsArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return agentWorkflowResult{}, err
	}
	commands := make([]blueprintsmodule.AgentEditBlueprintSlotCommand, 0, len(args.Items))
	for _, item := range args.Items {
		cmd, err := a.prepareAgentEditBlueprintSlotCommand(ctx, tenantID, userID, item)
		if err != nil {
			return agentWorkflowResult{}, err
		}
		commands = append(commands, cmd)
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return agentWorkflowResult{}, err
	}
	defer tx.Rollback()
	result, err := blueprintsmodule.ExecuteAgentEditBlueprintSlots(ctx, tx, commands)
	if err != nil {
		return agentWorkflowResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return agentWorkflowResult{}, err
	}
	return agentWorkflowResult{Workflow: agentWorkflowEditBlueprintSlots, Data: map[string]any{"examId": result.ExamID, "updatedSlots": result.UpdatedSlots}}, nil
}
