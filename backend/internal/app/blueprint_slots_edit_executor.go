package app

import (
	"context"
	"encoding/json"
	"fmt"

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
		parent, err := blueprintsmodule.ResolveExamSlotParent(ctx, a.db, item.SlotID)
		if err != nil {
			return agentWorkflowResult{}, err
		}
		access, err := a.resolveExamAccess(ctx, tenantID, &AuthContext{UserID: userID}, parent.ExamID)
		if err != nil || !access.Allows(ActionWrite) {
			return agentWorkflowResult{}, fmt.Errorf("exam write access required")
		}
		if errs := a.validateTenantKisiKisiPayload(ctx, tenantID, item.After); len(errs) > 0 {
			a.logger.Error("executeAgentEditBlueprintSlots rejected payload", "slotID", item.SlotID, "errors", errs, "after", item.After)
			return agentWorkflowResult{}, fmt.Errorf("invalid kisi-kisi update")
		}
		commands = append(commands, blueprintsmodule.AgentEditBlueprintSlotCommand{TenantID: tenantID, SlotID: item.SlotID, After: toDomainSlotPayload(item.After)})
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
