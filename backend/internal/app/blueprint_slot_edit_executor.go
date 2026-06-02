package app

import (
	"context"
	"encoding/json"
	"fmt"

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
	if args.SlotID == "" {
		return agentWorkflowResult{}, fmt.Errorf("slotId is required")
	}
	parent, err := blueprintsmodule.ResolveExamSlotParent(ctx, a.db, args.SlotID)
	if err != nil {
		return agentWorkflowResult{}, fmt.Errorf("slot not found")
	}
	if parent.TenantID != tenantID {
		return agentWorkflowResult{}, fmt.Errorf("slot tenant mismatch")
	}
	if parent.BlueprintStatus == "locked" {
		return agentWorkflowResult{}, fmt.Errorf("blueprint is locked")
	}
	access, err := a.resolveExamAccess(ctx, tenantID, &AuthContext{UserID: userID}, parent.ExamID)
	if err != nil || !access.Allows(ActionWrite) {
		return agentWorkflowResult{}, fmt.Errorf("exam write access required")
	}
	if errs := a.validateTenantKisiKisiPayload(ctx, tenantID, args.After); len(errs) > 0 {
		a.logger.Error("executeAgentEditBlueprintSlot rejected payload", "slotID", args.SlotID, "errors", errs, "after", args.After)
		return agentWorkflowResult{}, fmt.Errorf("invalid kisi-kisi update")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return agentWorkflowResult{}, err
	}
	defer tx.Rollback()
	updated, err := blueprintsmodule.UpdateBlueprintSlotAndTotals(ctx, tx, args.SlotID, parent.BlueprintID, toDomainSlotPayload(args.After))
	if err != nil {
		return agentWorkflowResult{}, err
	}
	if !updated {
		return agentWorkflowResult{}, fmt.Errorf("no changes")
	}
	if err := tx.Commit(); err != nil {
		return agentWorkflowResult{}, err
	}
	return agentWorkflowResult{Workflow: agentWorkflowEditBlueprintSlot, Data: map[string]any{"slotId": args.SlotID, "examId": parent.ExamID, "status": "updated"}}, nil
}
