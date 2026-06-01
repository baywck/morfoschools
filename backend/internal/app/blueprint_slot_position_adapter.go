package app

import (
	"context"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

func extractBlueprintSlotPositions(message string) []int {
	return blueprint.ExtractSlotPositions(message)
}

func (a *App) findExamBlueprintSlotIDByPosition(ctx context.Context, tenantID, examID string, position int) (string, error) {
	return blueprintsmodule.FindExamBlueprintSlotIDByPosition(ctx, a.db, tenantID, examID, position)
}
