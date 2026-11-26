package exams

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

// ErrStimulusGroupConflict mirrors the DB check constraint
// exam_questions_stimulus_xor_group_chk: a question carries a stimulus either
// directly (stimulus_id) or via its group, never both.
var ErrStimulusGroupConflict = errors.New("question carries its own stimulus and cannot join a group")

type MoveQuestionInput struct {
	TenantID   string
	QuestionID string
	SectionID  *string
	GroupID    *string
	SortOrder  *int
}

type MoveQuestionResult struct {
	Changed bool
}

func MoveQuestion(ctx context.Context, db Transactioner, input MoveQuestionInput) (MoveQuestionResult, error) {
	if input.SectionID == nil && input.GroupID == nil && input.SortOrder == nil {
		return MoveQuestionResult{Changed: false}, nil
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return MoveQuestionResult{}, err
	}
	defer tx.Rollback()

	// Surface the stimulus-XOR-group invariant as a typed error instead of
	// letting the DB check constraint abort with a raw 23514.
	if input.GroupID != nil && *input.GroupID != "" {
		var hasStimulus bool
		if err := tx.QueryRowContext(ctx,
			`SELECT stimulus_id IS NOT NULL FROM exam_questions WHERE id = $1 AND tenant_id = $2`,
			input.QuestionID, input.TenantID,
		).Scan(&hasStimulus); err != nil {
			return MoveQuestionResult{}, err
		}
		if hasStimulus {
			return MoveQuestionResult{}, ErrStimulusGroupConflict
		}
	}

	parts := []string{"updated_at = now()"}
	args := []any{}
	idx := 1
	add := func(col string, val any) {
		parts = append(parts, col+" = $"+strconv.Itoa(idx))
		args = append(args, val)
		idx++
	}
	if input.SectionID != nil {
		if *input.SectionID == "" {
			parts = append(parts, "section_id = NULL")
		} else {
			add("section_id", *input.SectionID)
		}
	}
	if input.GroupID != nil {
		if *input.GroupID == "" {
			parts = append(parts, "group_id = NULL")
		} else {
			add("group_id", *input.GroupID)
		}
	}
	if input.SortOrder != nil {
		add("sort_order", *input.SortOrder)
	}

	q := "UPDATE exam_questions SET " + joinComma(parts) +
		" WHERE id = $" + strconv.Itoa(idx) +
		" AND tenant_id = $" + strconv.Itoa(idx+1)
	args = append(args, input.QuestionID, input.TenantID)
	res, err := tx.ExecContext(ctx, q, args...)
	if err != nil {
		return MoveQuestionResult{}, err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return MoveQuestionResult{}, sql.ErrNoRows
	}
	if err := tx.Commit(); err != nil {
		return MoveQuestionResult{}, err
	}
	return MoveQuestionResult{Changed: true}, nil
}
