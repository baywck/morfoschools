package blueprints

import (
	"context"

	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
)

type TemplateSlotParent struct {
	TemplateID string
	TenantID   string
}

func InsertSlot(ctx context.Context, db Queryer, table, parentCol, parentID string, position int, p blueprintsdomain.SlotPayload) (string, error) {
	q, args := blueprintsdomain.BuildSlotInsertSQL(table, parentCol, parentID, position, p)
	var id string
	err := db.QueryRowContext(ctx, q, args...).Scan(&id)
	return id, err
}

func ResolveTemplateSlotParent(ctx context.Context, db Queryer, slotID string) (TemplateSlotParent, error) {
	var parent TemplateSlotParent
	err := db.QueryRowContext(ctx, `
		SELECT t.id::text, t.tenant_id::text
		  FROM blueprint_template_slots s
		  JOIN blueprint_templates t ON t.id = s.template_id
		 WHERE s.id = $1`, slotID,
	).Scan(&parent.TemplateID, &parent.TenantID)
	return parent, err
}

func UpdateSlot(ctx context.Context, db Execer, table, slotID string, p blueprintsdomain.SlotPayload) (bool, error) {
	q, args := blueprintsdomain.BuildSlotUpdateSQL(table, slotID, p)
	if q == "" {
		return false, nil
	}
	_, err := db.ExecContext(ctx, q, args...)
	return err == nil, err
}

func DeleteTemplateSlot(ctx context.Context, db Execer, slotID string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM blueprint_template_slots WHERE id = $1`, slotID)
	return err
}
