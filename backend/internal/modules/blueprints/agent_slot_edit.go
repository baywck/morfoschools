package blueprints

import (
	"context"
	"fmt"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
)

type AgentEditBlueprintSlotCommand struct {
	TenantID string
	SlotID   string
	After    blueprintdomain.SlotPayload
}

type AgentEditBlueprintSlotResult struct {
	SlotID string
	ExamID string
	Status string
}

func ExecuteAgentEditBlueprintSlot(ctx context.Context, tx DBTX, cmd AgentEditBlueprintSlotCommand) (AgentEditBlueprintSlotResult, error) {
	if cmd.SlotID == "" {
		return AgentEditBlueprintSlotResult{}, fmt.Errorf("slotId is required")
	}
	parent, err := ResolveExamSlotParent(ctx, tx, cmd.SlotID)
	if err != nil {
		return AgentEditBlueprintSlotResult{}, fmt.Errorf("slot not found")
	}
	if parent.TenantID != cmd.TenantID {
		return AgentEditBlueprintSlotResult{}, fmt.Errorf("slot tenant mismatch")
	}
	if parent.BlueprintStatus == "locked" {
		return AgentEditBlueprintSlotResult{}, fmt.Errorf("blueprint is locked")
	}
	updated, err := UpdateBlueprintSlotAndTotals(ctx, tx, cmd.SlotID, parent.BlueprintID, cmd.After)
	if err != nil {
		return AgentEditBlueprintSlotResult{}, err
	}
	if !updated {
		return AgentEditBlueprintSlotResult{}, fmt.Errorf("no changes")
	}
	return AgentEditBlueprintSlotResult{SlotID: cmd.SlotID, ExamID: parent.ExamID, Status: "updated"}, nil
}
