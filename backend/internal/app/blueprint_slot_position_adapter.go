package app

import (
	"context"

	blueprint "morfoschools/backend/internal/app/agents/blueprint"
)

func extractBlueprintSlotPositions(message string) []int {
	return blueprint.ExtractSlotPositions(message)
}

func (a *App) findExamBlueprintSlotIDByPosition(ctx context.Context, tenantID, examID string, position int) (string, error) {
	var slotID string
	err := a.db.QueryRowContext(ctx, `
		SELECT s.id::text
		  FROM exam_blueprint_slots s
		  JOIN exam_blueprints b ON b.id=s.exam_blueprint_id
		 WHERE (NULLIF($1,'')::uuid IS NULL OR b.tenant_id=NULLIF($1,'')::uuid) AND b.exam_id=$2 AND s.position=$3
		 LIMIT 1`, tenantID, examID, position).Scan(&slotID)
	return slotID, err
}
