package blueprints

import (
	"context"
	"fmt"
	"strings"
)

type ExportExamBlueprintToTemplateInput struct {
	TenantID     string
	ExamID       string
	OwnerUserID  string
	Title        string
	Description  string
	SubjectCode  string
	GradeOrPhase string
}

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

type CloneBlueprintErrorKind string

const (
	CloneBlueprintErrorUnknown          CloneBlueprintErrorKind = "unknown"
	CloneBlueprintErrorExamNotFound     CloneBlueprintErrorKind = "exam_not_found"
	CloneBlueprintErrorExamNotDraft     CloneBlueprintErrorKind = "exam_not_draft"
	CloneBlueprintErrorBlueprintExists  CloneBlueprintErrorKind = "blueprint_exists"
	CloneBlueprintErrorTemplateNotFound CloneBlueprintErrorKind = "template_not_found"
)

func ClassifyCloneBlueprintError(err error) CloneBlueprintErrorKind {
	if err == nil {
		return CloneBlueprintErrorUnknown
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "exam_not_found"):
		return CloneBlueprintErrorExamNotFound
	case strings.Contains(msg, "exam_not_draft"):
		return CloneBlueprintErrorExamNotDraft
	case strings.Contains(msg, "blueprint_exists"):
		return CloneBlueprintErrorBlueprintExists
	case strings.Contains(msg, "template_not_found"):
		return CloneBlueprintErrorTemplateNotFound
	default:
		return CloneBlueprintErrorUnknown
	}
}

func IsNoBlueprintExportError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "no_blueprint")
}

func ExportExamBlueprintToTemplate(ctx context.Context, db WorkflowDB, input ExportExamBlueprintToTemplateInput) (string, error) {
	var srcID, curriculumID, blueprintType, srcSubject, srcGrade string
	var strictCoverage bool
	err := db.QueryRowContext(ctx, `
		SELECT id::text, curriculum_id::text, blueprint_type,
		       COALESCE(subject_code, ''), COALESCE(grade_or_phase, ''),
		       strict_coverage
		  FROM exam_blueprints
		 WHERE exam_id = $1 AND tenant_id = $2`, input.ExamID, input.TenantID).Scan(&srcID, &curriculumID, &blueprintType, &srcSubject, &srcGrade, &strictCoverage)
	if err != nil {
		return "", fmt.Errorf("no_blueprint: %w", err)
	}
	if s := strings.TrimSpace(input.SubjectCode); s != "" {
		srcSubject = s
	}
	if g := strings.TrimSpace(input.GradeOrPhase); g != "" {
		srcGrade = g
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var newTemplateID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO blueprint_templates (
		    tenant_id, owner_user_id, title, description,
		    curriculum_id, subject_code, grade_or_phase, blueprint_type,
		    strict_coverage, status, version
		) VALUES ($1, $2, $3, NULLIF($4,''),
		          $5, NULLIF($6,''), NULLIF($7,''), $8,
		          $9, 'draft', 1)
		RETURNING id::text`, input.TenantID, input.OwnerUserID, input.Title, strings.TrimSpace(input.Description), curriculumID, srcSubject, srcGrade, blueprintType, strictCoverage).Scan(&newTemplateID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO blueprint_template_slots (
		    template_id, position,
		    competency_id, competency_code, competency_description,
		    materi, indikator, cognitive_level, difficulty,
		    question_type, points, stimulus_id,
		    cp_element_id, capaian_pembelajaran, elemen_cp,
		    tujuan_pembelajaran, materi_pokok, kelas,
		    semester, indikator_soal
		)
		SELECT $1, row_number() OVER (ORDER BY `+ItemOrderBy+`) - 1,
		       q.competency_id, q.competency_code, q.competency_description,
		       q.materi, q.indikator, q.cognitive_level, q.difficulty,
		       q.question_type, q.points, q.stimulus_id,
		       q.cp_element_id, q.capaian_pembelajaran, q.elemen_cp,
		       q.tujuan_pembelajaran, q.materi_pokok, q.kelas,
		       q.semester, q.indikator_soal
		  FROM exam_questions q
		 WHERE q.exam_id = (SELECT exam_id FROM exam_blueprints WHERE id = $2)
		   AND `+HasKisiSpec+`
		 ORDER BY `+ItemOrderBy, newTemplateID, srcID); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return newTemplateID, nil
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

	// ADR-0017: one INSERT — each template slot becomes one spec-only exam item
	// (exam_questions row with content = ''). Only seed when the exam has no
	// items yet, to avoid clobbering existing authored questions.
	var firstSectionID string
	if err := tx.QueryRowContext(ctx, `SELECT id::text FROM exam_sections WHERE exam_id = $1 AND tenant_id = $2 ORDER BY sort_order ASC, created_at ASC LIMIT 1`, input.ExamID, input.TenantID).Scan(&firstSectionID); err != nil {
		return CloneBlueprintResult{}, err
	}
	var existingQuestionCount int
	_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM exam_questions WHERE exam_id = $1 AND tenant_id = $2`, input.ExamID, input.TenantID).Scan(&existingQuestionCount)
	if existingQuestionCount == 0 {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO exam_questions (
			    tenant_id, exam_id, section_id,
			    question_type, content, points, sort_order, scoring_mode, content_hash, created_by,
			    competency_id, competency_code, competency_description,
			    materi, indikator, cognitive_level, difficulty, stimulus_id,
			    cp_element_id, capaian_pembelajaran, elemen_cp,
			    tujuan_pembelajaran, materi_pokok, kelas, semester, indikator_soal
			)
			SELECT $1, $2, $3::uuid,
			       COALESCE(t.question_type, 'multiple_choice'), '', t.points, t.position, 'correct_all', NULL, $4,
			       t.competency_id, t.competency_code, t.competency_description,
			       t.materi, t.indikator, t.cognitive_level, t.difficulty, t.stimulus_id,
			       t.cp_element_id, t.capaian_pembelajaran, t.elemen_cp,
			       t.tujuan_pembelajaran, t.materi_pokok, t.kelas, t.semester, t.indikator_soal
			  FROM blueprint_template_slots t
			 WHERE t.template_id = $5
			 ORDER BY t.position`, input.TenantID, input.ExamID, firstSectionID, input.UserID, input.TemplateID); err != nil {
			return CloneBlueprintResult{}, err
		}
	}
	if err := RecomputeExamBlueprintTotals(ctx, tx, newBlueprintID); err != nil {
		return CloneBlueprintResult{}, err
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
