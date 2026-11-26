package blueprints

import (
	"context"
	"database/sql"
	"errors"

	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
	"morfoschools/backend/internal/platform/aiaudit"
)

// AIAudit identifies one LLM-selected, authenticated mutation. It contains no
// inferred intent: values come from typed tool/runtime context. Alias of the
// shared aiaudit.Audit so existing call sites keep compiling.
type AIAudit = aiaudit.Audit

func insertAIDomainAudit(ctx context.Context, tx Execer, audit AIAudit, action, resourceType, resourceID string) error {
	return aiaudit.Insert(ctx, tx, audit, action, resourceType, resourceID)
}

// BulkInsertExamSlotsByAI appends spec-only exam items (exam_questions rows with
// content = ”) to the exam behind blueprintID. ADR-0017: items are questions.
func BulkInsertExamSlotsByAI(ctx context.Context, db *sql.DB, blueprintID string, slots []blueprintsdomain.SlotPayload, audit AIAudit) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	ec, err := resolveBlueprintExamContext(ctx, tx, blueprintID)
	if err != nil {
		return 0, err
	}
	var nextPosition int
	if err = tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(sort_order), -1) + 1 FROM exam_questions WHERE exam_id = $1`,
		ec.ExamID,
	).Scan(&nextPosition); err != nil {
		return 0, err
	}
	for _, slot := range slots {
		position := defaultInt(slot.Position, nextPosition)
		nextPosition = position + 1
		q, args := blueprintsdomain.BuildQuestionSpecInsertSQL(ec.TenantID, ec.ExamID, ec.SectionID, position, slot)
		var id string
		if err = tx.QueryRowContext(ctx, q, args...).Scan(&id); err != nil {
			return 0, err
		}
	}
	if err = RecomputeExamBlueprintTotals(ctx, tx, blueprintID); err != nil {
		return 0, err
	}
	if err = insertAIDomainAudit(ctx, tx, audit, "exam_blueprint.slots.created", "exam_blueprint", blueprintID); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return len(slots), nil
}

// ErrFilledRowTypeChange guards against silently retyping an item whose
// question content is already authored (content/options were written for the
// old type; a spec-side type flip would orphan them).
var ErrFilledRowTypeChange = errors.New("item already has authored question content; change the type from the question editor instead")

// UpdateExamSlotByAI updates the spec side of one exam item row (questionID).
func UpdateExamSlotByAI(ctx context.Context, db *sql.DB, questionID, blueprintID string, payload blueprintsdomain.SlotPayload, audit AIAudit) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if payload.QuestionType != nil && *payload.QuestionType != "" {
		var currentType string
		var hasContent bool
		if err = tx.QueryRowContext(ctx,
			`SELECT question_type, content <> '' FROM exam_questions WHERE id = $1 AND tenant_id = NULLIF($2,'')::uuid`,
			questionID, audit.TenantID,
		).Scan(&currentType, &hasContent); err != nil {
			return err
		}
		if hasContent && currentType != *payload.QuestionType {
			return ErrFilledRowTypeChange
		}
	}
	if _, err = UpdateBlueprintSlotAndTotals(ctx, tx, audit.TenantID, questionID, blueprintID, payload); err != nil {
		return err
	}
	if err = insertAIDomainAudit(ctx, tx, audit, "exam_blueprint.slot.updated", "exam_blueprint_slot", questionID); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteExamSlotByAI deletes one exam item row (questionID) — spec + content.
func DeleteExamSlotByAI(ctx context.Context, db *sql.DB, questionID, blueprintID string, audit AIAudit) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = DeleteExamBlueprintSlot(ctx, tx, audit.TenantID, questionID); err != nil {
		return err
	}
	if err = RecomputeExamBlueprintTotals(ctx, tx, blueprintID); err != nil {
		return err
	}
	if err = insertAIDomainAudit(ctx, tx, audit, "exam_blueprint.slot.deleted", "exam_blueprint_slot", questionID); err != nil {
		return err
	}
	return tx.Commit()
}
