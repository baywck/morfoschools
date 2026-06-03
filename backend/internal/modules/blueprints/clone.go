package blueprints

import (
	"context"
	"fmt"
)

type CloneBlueprintInput struct {
	TenantID   string
	ExamID     string
	TemplateID string
	Replace    bool
	UserID     string
}

type CloneBlueprintResult struct {
	BlueprintID string
	Replaced    bool
}

func CloneTemplateToExam(ctx context.Context, db WorkflowDB, input CloneBlueprintInput) (CloneBlueprintResult, error) {
	var examStatus string
	if err := db.QueryRowContext(ctx, `SELECT status FROM exams WHERE id = $1 AND tenant_id = $2`, input.ExamID, input.TenantID).Scan(&examStatus); err != nil {
		return CloneBlueprintResult{}, fmt.Errorf("exam_not_found: %w", err)
	}
	if examStatus != "draft" {
		return CloneBlueprintResult{}, fmt.Errorf("exam_not_draft")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return CloneBlueprintResult{}, err
	}
	defer tx.Rollback()

	var result CloneBlueprintResult
	var existingID string
	_ = tx.QueryRowContext(ctx, `SELECT id::text FROM exam_blueprints WHERE exam_id = $1`, input.ExamID).Scan(&existingID)
	if existingID != "" {
		if !input.Replace {
			return CloneBlueprintResult{}, fmt.Errorf("blueprint_exists")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM exam_blueprints WHERE id = $1`, existingID); err != nil {
			return CloneBlueprintResult{}, err
		}
		result.Replaced = true
	}

	var title, description, blueprintType, status string
	var curriculumID, subjectCode, gradeOrPhase string
	var strictCoverage bool
	var version int
	err = tx.QueryRowContext(ctx, `
		SELECT title, COALESCE(description, ''), curriculum_id::text,
		       COALESCE(subject_code, ''), COALESCE(grade_or_phase, ''),
		       blueprint_type, strict_coverage, status, version
		  FROM blueprint_templates
		 WHERE id = $1 AND tenant_id = $2`, input.TemplateID, input.TenantID).Scan(&title, &description, &curriculumID, &subjectCode, &gradeOrPhase, &blueprintType, &strictCoverage, &status, &version)
	if err != nil {
		return CloneBlueprintResult{}, fmt.Errorf("template_not_found: %w", err)
	}

	var newBlueprintID string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO exam_blueprints (
		    tenant_id, exam_id, source_template_id, source_template_version,
		    created_via, title, description, curriculum_id,
		    subject_code, grade_or_phase, blueprint_type,
		    strict_coverage, status
		) VALUES ($1, $2, $3, $4, 'template_clone', $5, NULLIF($6, ''),
		          $7, NULLIF($8, ''), NULLIF($9, ''), $10, $11, 'draft')
		RETURNING id::text`, input.TenantID, input.ExamID, input.TemplateID, version, title, description, curriculumID, subjectCode, gradeOrPhase, blueprintType, strictCoverage).Scan(&newBlueprintID)
	if err != nil {
		return CloneBlueprintResult{}, err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO exam_blueprint_slots (
		    exam_blueprint_id, position,
		    competency_id, competency_code, competency_description,
		    materi, indikator, cognitive_level, difficulty,
		    question_type, points, stimulus_id,
		    cp_element_id, capaian_pembelajaran, elemen_cp,
		    tujuan_pembelajaran, materi_pokok, kelas,
		    semester, indikator_soal
		)
		SELECT $1, position,
		       competency_id, competency_code, competency_description,
		       materi, indikator, cognitive_level, difficulty,
		       question_type, points, stimulus_id,
		       cp_element_id, capaian_pembelajaran, elemen_cp,
		       tujuan_pembelajaran, materi_pokok, kelas,
		       semester, indikator_soal
		  FROM blueprint_template_slots
		 WHERE template_id = $2
		 ORDER BY position`, newBlueprintID, input.TemplateID); err != nil {
		return CloneBlueprintResult{}, err
	}

	if err := RecomputeExamBlueprintTotals(ctx, tx, newBlueprintID); err != nil {
		return CloneBlueprintResult{}, err
	}

	var firstSectionID string
	if err := tx.QueryRowContext(ctx, `SELECT id::text FROM exam_sections WHERE exam_id = $1 AND tenant_id = $2 ORDER BY sort_order ASC, created_at ASC LIMIT 1`, input.ExamID, input.TenantID).Scan(&firstSectionID); err != nil {
		return CloneBlueprintResult{}, err
	}
	var existingQuestionCount int
	_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM exam_questions WHERE exam_id = $1 AND tenant_id = $2`, input.ExamID, input.TenantID).Scan(&existingQuestionCount)
	if existingQuestionCount == 0 {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO exam_questions (
			    tenant_id, exam_id, section_id, blueprint_slot_id,
			    question_type, content, points, sort_order, scoring_mode,
			    content_hash, created_by
			)
			SELECT $1, $2, $3::uuid, s.id,
			       s.question_type, '', s.points, s.position, 'correct_all',
			       NULL, $4
			  FROM exam_blueprint_slots s
			 WHERE s.exam_blueprint_id = $5
			 ORDER BY s.position`, input.TenantID, input.ExamID, firstSectionID, input.UserID, newBlueprintID); err != nil {
			return CloneBlueprintResult{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE exams SET uses_kisi_kisi = true, updated_at = now() WHERE id = $1 AND tenant_id = $2`, input.ExamID, input.TenantID); err != nil {
		return CloneBlueprintResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return CloneBlueprintResult{}, err
	}
	result.BlueprintID = newBlueprintID
	return result, nil
}
