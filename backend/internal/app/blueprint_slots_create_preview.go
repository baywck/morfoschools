package app

import (
	"context"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

func (a *App) buildAgentCreateBlueprintSlotsPreview(ctx context.Context, tenantID string, args agentCreateBlueprintSlotsArgs) string {
	return blueprintsmodule.BuildAgentCreateBlueprintSlotsPreview(ctx, a.db, tenantID, blueprintsmodule.AgentCreateBlueprintSlotsPreviewInput{
		ExamID:   args.ExamID,
		Topic:    args.Topic,
		CPStatus: args.CPStatus,
		CPSource: args.CPSource,
		Warnings: args.Warnings,
		Slots:    args.Slots,
	})
}
