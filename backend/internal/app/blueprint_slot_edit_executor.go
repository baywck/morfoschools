package app

import (
	"context"
	"encoding/json"
	"fmt"

	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
)

func (a *App) executeAgentEditBlueprintSlot(ctx context.Context, tenantID, userID string, raw json.RawMessage) (agentWorkflowResult, error) {
	var args agentEditBlueprintSlotArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return agentWorkflowResult{}, err
	}
	if args.SlotID == "" {
		return agentWorkflowResult{}, fmt.Errorf("slotId is required")
	}
	var examID, blueprintID, status, slotTenant string
	if err := a.db.QueryRowContext(ctx, `
		SELECT b.exam_id::text, b.id::text, b.status, b.tenant_id::text
		  FROM exam_blueprint_slots s
		  JOIN exam_blueprints b ON b.id=s.exam_blueprint_id
		 WHERE s.id=$1`, args.SlotID).Scan(&examID, &blueprintID, &status, &slotTenant); err != nil {
		return agentWorkflowResult{}, fmt.Errorf("slot not found")
	}
	if slotTenant != tenantID {
		return agentWorkflowResult{}, fmt.Errorf("slot tenant mismatch")
	}
	if status == "locked" {
		return agentWorkflowResult{}, fmt.Errorf("blueprint is locked")
	}
	access, err := a.resolveExamAccess(ctx, tenantID, &AuthContext{UserID: userID}, examID)
	if err != nil || !access.Allows(ActionWrite) {
		return agentWorkflowResult{}, fmt.Errorf("exam write access required")
	}
	if errs := a.validateTenantKisiKisiPayload(ctx, tenantID, args.After); len(errs) > 0 {
		a.logger.Error("executeAgentEditBlueprintSlot rejected payload", "slotID", args.SlotID, "errors", errs, "after", args.After)
		return agentWorkflowResult{}, fmt.Errorf("invalid kisi-kisi update")
	}
	q, qArgs := blueprintsdomain.BuildSlotUpdateSQL("exam_blueprint_slots", args.SlotID, toDomainSlotPayload(args.After))
	if q == "" {
		return agentWorkflowResult{}, fmt.Errorf("no changes")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return agentWorkflowResult{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, q, qArgs...); err != nil {
		return agentWorkflowResult{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE exam_blueprints SET
		    total_slots=(SELECT COUNT(*) FROM exam_blueprint_slots WHERE exam_blueprint_id=$1),
		    total_points=(SELECT COALESCE(SUM(points),0) FROM exam_blueprint_slots WHERE exam_blueprint_id=$1),
		    updated_at=now()
		 WHERE id=$1`, blueprintID); err != nil {
		return agentWorkflowResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return agentWorkflowResult{}, err
	}
	return agentWorkflowResult{Workflow: agentWorkflowEditBlueprintSlot, Data: map[string]any{"slotId": args.SlotID, "examId": examID, "status": "updated"}}, nil
}
