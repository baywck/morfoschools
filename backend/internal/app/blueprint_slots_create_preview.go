package app

import "context"

func (a *App) buildAgentCreateBlueprintSlotsPreview(ctx context.Context, tenantID string, args agentCreateBlueprintSlotsArgs) string {
	return a.blueprintAgentWorkflowService().BuildCreateBlueprintSlotsPreview(ctx, tenantID, toBlueprintModuleCreateSlotsArgs(args))
}
