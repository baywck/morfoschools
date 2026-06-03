package exams

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

type AgentEditExamCommand struct {
	ExamID                string
	TenantID              string
	Title                 *string
	Description           *string
	SubjectID             *string
	GradeLevel            *string
	ExamType              *string
	DurationMinutes       *int
	MaxScore              *float64
	PassingScore          *float64
	ShuffleQuestions      *bool
	ShuffleOptions        *bool
	ShowResultImmediately *bool
	UsesKisiKisi          *bool
}

type AgentEditExamState struct {
	Status       string
	UsesKisiKisi bool
	OwnerID      string
}

type AgentEditExamResult struct {
	BlueprintID string
}

func ExecuteAgentEditExam(ctx context.Context, db Transactioner, cmd AgentEditExamCommand, ensureBlueprint func(context.Context, DBTX, string, string, string) (string, error)) (AgentEditExamResult, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return AgentEditExamResult{}, err
	}
	defer tx.Rollback()
	if err := UpdateExamFromAgentCommand(ctx, tx, cmd); err != nil {
		return AgentEditExamResult{}, err
	}
	var result AgentEditExamResult
	if cmd.UsesKisiKisi != nil && *cmd.UsesKisiKisi && ensureBlueprint != nil {
		result.BlueprintID, err = ensureBlueprint(ctx, tx, cmd.TenantID, cmd.ExamID, "Kisi-Kisi")
		if err != nil {
			return AgentEditExamResult{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return AgentEditExamResult{}, err
	}
	return result, nil
}

func ExamExists(ctx context.Context, db Queryer, tenantID, examID string) bool {
	var exists bool
	_ = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM exams WHERE id=$1 AND tenant_id=$2)`, examID, tenantID).Scan(&exists)
	return exists
}

func LoadAgentEditExamState(ctx context.Context, db Queryer, tenantID, examID string) (AgentEditExamState, error) {
	var state AgentEditExamState
	err := db.QueryRowContext(ctx, `SELECT status, uses_kisi_kisi, owner_user_id::text FROM exams WHERE id=$1 AND tenant_id=$2`, examID, tenantID).Scan(&state.Status, &state.UsesKisiKisi, &state.OwnerID)
	if err == sql.ErrNoRows {
		return AgentEditExamState{}, err
	}
	return state, err
}

func UpdateExamFromAgentCommand(ctx context.Context, tx Execer, cmd AgentEditExamCommand) error {
	parts := []string{"updated_at = now()"}
	vals := []any{}
	idx := 1
	add := func(col string, val any) {
		parts = append(parts, fmt.Sprintf("%s = $%d", col, idx))
		vals = append(vals, val)
		idx++
	}
	if cmd.Title != nil {
		add("title", strings.TrimSpace(*cmd.Title))
	}
	if cmd.Description != nil {
		add("description", *cmd.Description)
	}
	if cmd.SubjectID != nil {
		if strings.TrimSpace(*cmd.SubjectID) == "" {
			parts = append(parts, "subject_id = NULL")
		} else {
			add("subject_id", *cmd.SubjectID)
		}
	}
	if cmd.GradeLevel != nil {
		if strings.TrimSpace(*cmd.GradeLevel) == "" {
			parts = append(parts, "grade_level = NULL")
		} else {
			add("grade_level", strings.TrimSpace(*cmd.GradeLevel))
		}
	}
	if cmd.ExamType != nil {
		add("exam_type", *cmd.ExamType)
	}
	if cmd.DurationMinutes != nil {
		add("duration_minutes", *cmd.DurationMinutes)
	}
	if cmd.MaxScore != nil {
		add("max_score", *cmd.MaxScore)
	}
	if cmd.PassingScore != nil {
		add("passing_score", *cmd.PassingScore)
	}
	if cmd.ShuffleQuestions != nil {
		add("shuffle_questions", *cmd.ShuffleQuestions)
	}
	if cmd.ShuffleOptions != nil {
		add("shuffle_options", *cmd.ShuffleOptions)
	}
	if cmd.ShowResultImmediately != nil {
		add("show_result_immediately", *cmd.ShowResultImmediately)
	}
	if cmd.UsesKisiKisi != nil {
		add("uses_kisi_kisi", *cmd.UsesKisiKisi)
	}
	q := "UPDATE exams SET " + strings.Join(parts, ", ") + fmt.Sprintf(" WHERE id = $%d AND tenant_id = $%d", idx, idx+1)
	vals = append(vals, cmd.ExamID, cmd.TenantID)
	_, err := tx.ExecContext(ctx, q, vals...)
	return err
}
