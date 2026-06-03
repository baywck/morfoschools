package blueprints

import (
	"context"
	"database/sql"
	"errors"

	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
)

func EnsureExamBlueprint(ctx context.Context, tx DBTX, tenantID, examID string) (string, error) {
	var title string
	_ = tx.QueryRowContext(ctx,
		`SELECT title FROM exams WHERE id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&title)
	return EnsureExamBlueprintWithTitle(ctx, tx, tenantID, examID, title)
}

func EnsureExamBlueprintWithTitle(ctx context.Context, tx DBTX, tenantID, examID, title string) (string, error) {
	var blueprintID string
	err := tx.QueryRowContext(ctx,
		`SELECT id::text FROM exam_blueprints WHERE exam_id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&blueprintID)
	if err == nil {
		return blueprintID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}

	var curriculumID string
	if err := tx.QueryRowContext(ctx,
		`SELECT id::text FROM curricula WHERE code = 'merdeka' LIMIT 1`,
	).Scan(&curriculumID); err != nil {
		return "", err
	}

	if title == "" {
		title = "Kisi-Kisi"
	}

	if err := tx.QueryRowContext(ctx, `
		INSERT INTO exam_blueprints (
		    tenant_id, exam_id, source_template_id, source_template_version,
		    created_via, title, description, curriculum_id,
		    blueprint_type, total_slots, total_points, strict_coverage, status
		) VALUES ($1, $2, NULL, NULL, 'manual', $3, NULL, $4,
		          'reguler', 0, 0, false, 'draft')
		RETURNING id::text`,
		tenantID, examID, title, curriculumID,
	).Scan(&blueprintID); err != nil {
		return "", err
	}
	return blueprintID, nil
}

func AppendExamBlueprintSlot(ctx context.Context, tx DBTX, blueprintID string, p blueprintsdomain.SlotPayload) (string, error) {
	var nextPos int
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(position), -1) + 1 FROM exam_blueprint_slots WHERE exam_blueprint_id = $1`,
		blueprintID,
	).Scan(&nextPos); err != nil {
		return "", err
	}
	q, args := blueprintsdomain.BuildSlotInsertSQL("exam_blueprint_slots", "exam_blueprint_id", blueprintID, nextPos, p)
	var id string
	if err := tx.QueryRowContext(ctx, q, args...).Scan(&id); err != nil {
		return "", err
	}
	if err := RecomputeExamBlueprintTotals(ctx, tx, blueprintID); err != nil {
		return "", err
	}
	return id, nil
}

func RecomputeExamBlueprintTotals(ctx context.Context, tx Execer, blueprintID string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE exam_blueprints SET
		    total_slots  = (SELECT COUNT(*) FROM exam_blueprint_slots WHERE exam_blueprint_id = $1),
		    total_points = (SELECT COALESCE(SUM(points), 0) FROM exam_blueprint_slots WHERE exam_blueprint_id = $1),
		    updated_at = now()
		 WHERE id = $1`, blueprintID,
	)
	return err
}

func IsTemplateSlotLocked(ctx context.Context, db Queryer, tenantID, slotID string) (bool, error) {
	var templateID sql.NullString
	err := db.QueryRowContext(ctx, `
		SELECT b.source_template_id::text
		  FROM exam_blueprint_slots s
		  JOIN exam_blueprints b ON b.id = s.exam_blueprint_id
		 WHERE s.id = $1 AND s.tenant_id = $2`,
		slotID, tenantID,
	).Scan(&templateID)
	if err != nil {
		return false, err
	}
	return templateID.Valid && templateID.String != "", nil
}

func UpdateExamBlueprintSlot(ctx context.Context, tx Execer, slotID string, p blueprintsdomain.SlotPayload) (bool, error) {
	q, args := blueprintsdomain.BuildSlotUpdateSQL("exam_blueprint_slots", slotID, p)
	if q == "" {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, q, args...); err != nil {
		return false, err
	}
	return true, nil
}

func NextSlotPosition(ctx context.Context, db Queryer, table, parentCol, parentID string) int {
	var pos int
	_ = db.QueryRowContext(ctx,
		"SELECT COALESCE(MAX(position), -1) + 1 FROM "+table+" WHERE "+parentCol+" = $1",
		parentID,
	).Scan(&pos)
	return pos
}

func RecomputeBlueprintTotals(ctx context.Context, db Execer, parentTable, slotsTable, parentCol, parentID string) error {
	_, err := db.ExecContext(ctx, `
		UPDATE `+parentTable+` SET
		    total_slots = (SELECT COUNT(*) FROM `+slotsTable+` WHERE `+parentCol+` = $1),
		    total_points = (SELECT COALESCE(SUM(points), 0) FROM `+slotsTable+` WHERE `+parentCol+` = $1),
		    updated_at = now()
		 WHERE id = $1`, parentID)
	return err
}

type ExamBlueprintRef struct {
	BlueprintID string
	Status      string
}

func ResolveExamBlueprint(ctx context.Context, db Queryer, examID string) (ExamBlueprintRef, error) {
	var ref ExamBlueprintRef
	err := db.QueryRowContext(ctx,
		`SELECT id::text, status FROM exam_blueprints WHERE exam_id = $1`, examID,
	).Scan(&ref.BlueprintID, &ref.Status)
	return ref, err
}

func DeleteExamBlueprintSlot(ctx context.Context, db Execer, slotID string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM exam_blueprint_slots WHERE id = $1`, slotID)
	return err
}

type ExamSlotParent struct {
	ExamID          string
	BlueprintID     string
	BlueprintStatus string
	TenantID        string
}

func ResolveExamSlotParent(ctx context.Context, db Queryer, slotID string) (ExamSlotParent, error) {
	var parent ExamSlotParent
	err := db.QueryRowContext(ctx, `
		SELECT b.exam_id::text, b.id::text, b.status, b.tenant_id::text
		  FROM exam_blueprint_slots s
		  JOIN exam_blueprints b ON b.id = s.exam_blueprint_id
		 WHERE s.id = $1`, slotID,
	).Scan(&parent.ExamID, &parent.BlueprintID, &parent.BlueprintStatus, &parent.TenantID)
	return parent, err
}

func UpdateBlueprintSlotAndTotals(ctx context.Context, tx DBTX, slotID, blueprintID string, p blueprintsdomain.SlotPayload) (bool, error) {
	updated, err := UpdateSlot(ctx, tx, "exam_blueprint_slots", slotID, p)
	if err != nil || !updated {
		return updated, err
	}
	if err := RecomputeBlueprintTotals(ctx, tx, "exam_blueprints", "exam_blueprint_slots", "exam_blueprint_id", blueprintID); err != nil {
		return false, err
	}
	return true, nil
}
