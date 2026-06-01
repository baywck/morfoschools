package exams

import (
	"context"
	"database/sql"
)

func ValidateStimulusForExam(ctx context.Context, db Queryer, tenantID, examID, stimulusID string) map[string]string {
	errs := map[string]string{}
	var lifecycle string
	var parentExamID sql.NullString
	err := db.QueryRowContext(ctx,
		`SELECT lifecycle, parent_exam_id::text FROM stimuli WHERE id = $1 AND tenant_id = $2`,
		stimulusID, tenantID,
	).Scan(&lifecycle, &parentExamID)
	if err != nil {
		errs["stimulusId"] = "Stimulus not found in this tenant"
		return errs
	}
	switch lifecycle {
	case "shared":
		return errs
	case "exam_scoped":
		if !parentExamID.Valid || parentExamID.String != examID {
			errs["stimulusId"] = "Exam-scoped stimulus belongs to a different exam"
		}
		return errs
	default:
		errs["stimulusId"] = "Stimulus is archived; pick another"
		return errs
	}
}

func ValidateGroupForExam(ctx context.Context, db Queryer, tenantID, examID, groupID string) map[string]string {
	errs := map[string]string{}
	var groupExamID string
	err := db.QueryRowContext(ctx,
		`SELECT exam_id::text FROM exam_question_groups WHERE id = $1 AND tenant_id = $2`,
		groupID, tenantID,
	).Scan(&groupExamID)
	if err != nil {
		errs["groupId"] = "Group not found in this tenant"
		return errs
	}
	if groupExamID != examID {
		errs["groupId"] = "Group belongs to a different exam"
	}
	return errs
}

func ValidateSlotForExam(ctx context.Context, db Queryer, tenantID, examID, slotID string, forceLink bool, excludeQuestionID string) map[string]string {
	errs := map[string]string{}
	var slotExamID, blueprintStatus string
	err := db.QueryRowContext(ctx, `
		SELECT b.exam_id::text, b.status
		  FROM exam_blueprint_slots s
		  JOIN exam_blueprints b ON b.id = s.exam_blueprint_id
		 WHERE s.id = $1 AND b.tenant_id = $2`,
		slotID, tenantID,
	).Scan(&slotExamID, &blueprintStatus)
	if err != nil {
		errs["blueprintSlotId"] = "Slot not found in this tenant's blueprints"
		return errs
	}
	if slotExamID != examID {
		errs["blueprintSlotId"] = "Slot belongs to a different exam"
		return errs
	}
	if blueprintStatus == "locked" {
		errs["blueprintSlotId"] = "Blueprint is locked (parent exam is published)"
		return errs
	}
	if !forceLink {
		var existing string
		_ = db.QueryRowContext(ctx,
			`SELECT id::text FROM exam_questions WHERE blueprint_slot_id = $1 LIMIT 1`,
			slotID,
		).Scan(&existing)
		if existing != "" && existing != excludeQuestionID {
			errs["blueprintSlotId"] = "Slot already has a question. Pass forceLink=true to swap."
			return errs
		}
	}
	return errs
}

func ValidateSectionForExam(ctx context.Context, db Queryer, tenantID, examID, sectionID string) map[string]string {
	var sectionExamID string
	if err := db.QueryRowContext(ctx,
		`SELECT exam_id FROM exam_sections WHERE id = $1 AND tenant_id = $2`,
		sectionID, tenantID,
	).Scan(&sectionExamID); err != nil || sectionExamID != examID {
		return map[string]string{"sectionId": "Section does not belong to this exam"}
	}
	return nil
}

func QuestionContentDuplicateExists(ctx context.Context, db Queryer, tenantID, examID, contentHash, excludeQuestionID string) bool {
	if contentHash == "" {
		return false
	}
	var dupExists bool
	_ = db.QueryRowContext(ctx,
		`SELECT EXISTS(
		    SELECT 1 FROM exam_questions
		     WHERE exam_id = $1 AND tenant_id = $2 AND content_hash = $3 AND id <> $4
		)`,
		examID, tenantID, contentHash, excludeQuestionID,
	).Scan(&dupExists)
	return dupExists
}

func FirstSectionID(ctx context.Context, db Queryer, tenantID, examID string) (string, error) {
	var id string
	err := db.QueryRowContext(ctx, `
		SELECT id FROM exam_sections
		 WHERE exam_id = $1 AND tenant_id = $2
		 ORDER BY sort_order ASC, created_at ASC
		 LIMIT 1`,
		examID, tenantID,
	).Scan(&id)
	return id, err
}
