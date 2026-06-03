package blueprints

import (
	"context"
	"database/sql"

	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
)

type BulkInsertSlotsInput struct {
	Table     string
	ParentCol string
	ParentID  string
	Slots     []blueprintsdomain.SlotPayload
}

type BulkInsertSlotsResult struct {
	IDs []string
}

func BulkInsertSlots(ctx context.Context, db Transactioner, input BulkInsertSlotsInput) (BulkInsertSlotsResult, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return BulkInsertSlotsResult{}, err
	}
	defer tx.Rollback()

	nextPos := NextSlotPosition(ctx, tx, input.Table, input.ParentCol, input.ParentID)
	ids := make([]string, 0, len(input.Slots))
	for _, slot := range input.Slots {
		pos := defaultInt(slot.Position, nextPos)
		nextPos = pos + 1
		id, err := InsertSlot(ctx, tx, input.Table, input.ParentCol, input.ParentID, pos, slot)
		if err != nil {
			return BulkInsertSlotsResult{}, err
		}
		ids = append(ids, id)
	}
	if err := tx.Commit(); err != nil {
		return BulkInsertSlotsResult{}, err
	}
	return BulkInsertSlotsResult{IDs: ids}, nil
}

func AssignQuestionToSlotTransaction(ctx context.Context, db Transactioner, examID, slotID string, questionID *string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := AssignQuestionToSlot(ctx, tx, examID, slotID, questionID); err != nil {
		return err
	}
	return tx.Commit()
}

func defaultInt(v *int, fallback int) int {
	if v != nil {
		return *v
	}
	return fallback
}

var _ Transactioner = (*sql.DB)(nil)
