package blueprints

import (
	"context"

	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
)

type AgentSlotPayloadRow struct {
	ID       string
	Position int
	Payload  blueprintsdomain.SlotPayload
}

func LoadAgentSlotPayloadsByPosition(ctx context.Context, db Queryer, tenantID, examID string, positions []int) ([]AgentSlotPayloadRow, error) {
	out := make([]AgentSlotPayloadRow, 0, len(positions))
	for _, position := range positions {
		slotID, err := FindExamBlueprintSlotIDByPosition(ctx, db, tenantID, examID, position)
		if err != nil || slotID == "" {
			continue
		}
		payload, err := LoadSlotPayload(ctx, db, "exam_blueprint_slots", slotID)
		if err != nil {
			return nil, err
		}
		out = append(out, AgentSlotPayloadRow{ID: slotID, Position: position, Payload: payload})
	}
	return out, nil
}
