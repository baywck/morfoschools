package exams

import (
	"context"
	"strings"
)

type AgentCreateExamCommand struct {
	TenantID              string
	UserID                string
	Title                 string
	Description           string
	SubjectID             *string
	GradeLevel            *string
	ExamType              string
	DurationMinutes       *int
	MaxScore              float64
	PassingScore          float64
	ShuffleQuestions      bool
	ShuffleOptions        bool
	ShowResultImmediately bool
	UsesKisiKisi          bool
}

type AgentCreateExamResult struct {
	ExamID           string
	DefaultSectionID string
	BlueprintID      string
}

func ExecuteAgentCreateExam(ctx context.Context, db Transactioner, cmd AgentCreateExamCommand, ensureBlueprint func(context.Context, DBTX, string, string, string) (string, error)) (AgentCreateExamResult, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return AgentCreateExamResult{}, err
	}
	defer tx.Rollback()
	created, err := CreateExamWithDefaultSection(ctx, tx, cmd)
	if err != nil {
		return AgentCreateExamResult{}, err
	}
	if cmd.UsesKisiKisi && ensureBlueprint != nil {
		created.BlueprintID, err = ensureBlueprint(ctx, tx, cmd.TenantID, created.ExamID, strings.TrimSpace(cmd.Title))
		if err != nil {
			return AgentCreateExamResult{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return AgentCreateExamResult{}, err
	}
	return created, nil
}

func ResolveSubjectIDByName(ctx context.Context, db Queryer, tenantID, subjectName string) (string, error) {
	var subjectID string
	err := db.QueryRowContext(ctx, `SELECT id::text FROM subjects WHERE tenant_id=$1 AND lower(name)=lower($2) LIMIT 1`, tenantID, strings.TrimSpace(subjectName)).Scan(&subjectID)
	return subjectID, err
}

func CreateExamWithDefaultSection(ctx context.Context, tx DBTX, cmd AgentCreateExamCommand) (AgentCreateExamResult, error) {
	var result AgentCreateExamResult
	err := tx.QueryRowContext(ctx, `
		INSERT INTO exams (
		    tenant_id, title, description, subject_id, grade_level, exam_type,
		    duration_minutes, max_score, passing_score,
		    shuffle_questions, shuffle_options, show_result_immediately,
		    created_by, owner_user_id, status, uses_kisi_kisi
		) VALUES ($1, $2, NULLIF($3,''), NULLIF($4,'')::uuid, NULLIF($5,''), $6,
		          $7, $8, $9, $10, $11, $12, $13, $13, 'draft', $14)
		RETURNING id::text`,
		cmd.TenantID, strings.TrimSpace(cmd.Title), cmd.Description, ptrToString(cmd.SubjectID), ptrToString(cmd.GradeLevel), cmd.ExamType,
		cmd.DurationMinutes, cmd.MaxScore, cmd.PassingScore, cmd.ShuffleQuestions, cmd.ShuffleOptions, cmd.ShowResultImmediately,
		cmd.UserID, cmd.UsesKisiKisi,
	).Scan(&result.ExamID)
	if err != nil {
		return AgentCreateExamResult{}, err
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO exam_sections (tenant_id, exam_id, title, sort_order)
		VALUES ($1, $2, 'Section 1', 0)
		RETURNING id::text`, cmd.TenantID, result.ExamID).Scan(&result.DefaultSectionID); err != nil {
		return AgentCreateExamResult{}, err
	}
	return result, nil
}

func SubjectExists(ctx context.Context, db Queryer, tenantID, subjectID string) bool {
	var exists bool
	_ = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM subjects WHERE id=$1 AND tenant_id=$2)`, subjectID, tenantID).Scan(&exists)
	return exists
}

func CountSubjectsByName(ctx context.Context, db Queryer, tenantID, subjectName string) int {
	var count int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM subjects WHERE tenant_id=$1 AND lower(name)=lower($2)`, tenantID, strings.TrimSpace(subjectName)).Scan(&count)
	return count
}
