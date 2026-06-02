package blueprints

import (
	"context"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	"morfoschools/backend/internal/domain/questions"
)

func ValidateAgentCreateBlueprintSlots(ctx context.Context, db DB, tenantID, examID string, slots []questions.BlueprintSlotDraft) map[string]string {
	existingPositions := map[int]bool{}
	if examID != "" {
		rows, err := db.QueryContext(ctx, `
			SELECT s.position
			  FROM exam_blueprint_slots s
			  JOIN exam_blueprints b ON b.id=s.exam_blueprint_id
			 WHERE b.tenant_id=$1 AND b.exam_id=$2`, tenantID, examID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var position int
				if rows.Scan(&position) == nil && position > 0 {
					existingPositions[position] = true
				}
			}
		}
	}
	return blueprintdomain.ValidateCreateSlots(blueprintdomain.CreateSlotsArgs{ExamID: examID, Slots: slots}, existingPositions)
}
