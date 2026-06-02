package app

import (
	"context"
	"fmt"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

func (a *App) prepareAgentEditBlueprintSlotCommand(ctx context.Context, tenantID, userID string, args agentEditBlueprintSlotArgs) (blueprintsmodule.AgentEditBlueprintSlotCommand, error) {
	parent, err := blueprintsmodule.ResolveExamSlotParent(ctx, a.db, args.SlotID)
	if err != nil {
		return blueprintsmodule.AgentEditBlueprintSlotCommand{}, fmt.Errorf("slot not found")
	}
	access, err := a.resolveExamAccess(ctx, tenantID, &AuthContext{UserID: userID}, parent.ExamID)
	if err != nil || !access.Allows(ActionWrite) {
		return blueprintsmodule.AgentEditBlueprintSlotCommand{}, fmt.Errorf("exam write access required")
	}
	if errs := a.validateTenantKisiKisiPayload(ctx, tenantID, args.After); len(errs) > 0 {
		a.logger.Error("executeAgentEditBlueprintSlot rejected payload", "slotID", args.SlotID, "errors", errs, "after", args.After)
		return blueprintsmodule.AgentEditBlueprintSlotCommand{}, fmt.Errorf("invalid kisi-kisi update")
	}
	return blueprintsmodule.AgentEditBlueprintSlotCommand{TenantID: tenantID, SlotID: args.SlotID, After: toDomainSlotPayload(args.After)}, nil
}
