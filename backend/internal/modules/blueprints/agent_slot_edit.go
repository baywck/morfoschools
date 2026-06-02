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

type AgentEditBlueprintSlotsResult struct {
	ExamID       string
	UpdatedSlots int
}

func ExecuteAgentEditBlueprintSlots(ctx context.Context, tx DBTX, commands []AgentEditBlueprintSlotCommand) (AgentEditBlueprintSlotsResult, error) {
	if len(commands) == 0 {
		return AgentEditBlueprintSlotsResult{}, fmt.Errorf("items is required")
	}
	var result AgentEditBlueprintSlotsResult
	for _, cmd := range commands {
		item, err := ExecuteAgentEditBlueprintSlot(ctx, tx, cmd)
		if err != nil {
			return AgentEditBlueprintSlotsResult{}, err
		}
		result.UpdatedSlots++
		if result.ExamID == "" {
			result.ExamID = item.ExamID
		}
	}
	return result, nil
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
