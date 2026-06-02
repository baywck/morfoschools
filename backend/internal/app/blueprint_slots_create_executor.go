package app

import (
	"context"
	"encoding/json"
)

func (a *App) executeAgentCreateBlueprintSlots(ctx context.Context, tenantID, userID string, raw json.RawMessage) (agentWorkflowResult, error) {
	var args agentCreateBlueprintSlotsArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return agentWorkflowResult{}, err
	}
	blueprintID, created, err := a.blueprintAgentWorkflowService().ExecuteCreateBlueprintSlots(ctx, tenantID, userID, toBlueprintModuleCreateSlotsArgs(args))
	if err != nil {
		return agentWorkflowResult{}, err
	}
	return agentWorkflowResult{Workflow: agentWorkflowCreateBlueprintSlots, Data: map[string]any{"examId": args.ExamID, "blueprintId": blueprintID, "createdSlots": created}}, nil
}
