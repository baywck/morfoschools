package app

import (
	"context"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

func (a *App) validateAgentCreateBlueprintSlotsArgs(ctx context.Context, tenantID, userID string, args agentCreateBlueprintSlotsArgs) map[string]string {
	return a.blueprintAgentWorkflowService().ValidateCreateBlueprintSlots(ctx, tenantID, userID, toBlueprintModuleCreateSlotsArgs(args))
}

func appendBlueprintSlotQualityWarnings(args agentCreateBlueprintSlotsArgs) agentCreateBlueprintSlotsArgs {
	input := blueprintsmodule.AppendAgentCreateBlueprintSlotQualityWarnings(blueprintsmodule.AgentCreateBlueprintSlotsPreviewInput{
		Warnings: args.Warnings,
		Slots:    args.Slots,
	})
	args.Warnings = input.Warnings
	return args
}
