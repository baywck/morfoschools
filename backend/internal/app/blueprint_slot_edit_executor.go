package app

import (
	"context"
	"encoding/json"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

func (a *App) executeAgentEditBlueprintSlot(ctx context.Context, tenantID, userID string, raw json.RawMessage) (agentWorkflowResult, error) {
	var args agentEditBlueprintSlotArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return agentWorkflowResult{}, err
	}
	return a.executeParsedAgentEditBlueprintSlot(ctx, tenantID, userID, args)
}

func (a *App) executeParsedAgentEditBlueprintSlot(ctx context.Context, tenantID, userID string, args agentEditBlueprintSlotArgs) (agentWorkflowResult, error) {
	cmd, err := a.prepareAgentEditBlueprintSlotCommand(ctx, tenantID, userID, args)
	if err != nil {
		return agentWorkflowResult{}, err
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return agentWorkflowResult{}, err
	}
	defer tx.Rollback()
	result, err := blueprintsmodule.ExecuteAgentEditBlueprintSlot(ctx, tx, cmd)
	if err != nil {
		return agentWorkflowResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return agentWorkflowResult{}, err
	}
	return agentWorkflowResult{Workflow: agentWorkflowEditBlueprintSlot, Data: map[string]any{"slotId": result.SlotID, "examId": result.ExamID, "status": result.Status}}, nil
}
