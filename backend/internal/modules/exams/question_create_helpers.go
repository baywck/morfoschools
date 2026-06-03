package exams

import (
	"context"
	"database/sql"
)

type Beginner interface {
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

type CreateQuestionTxResult struct {
	QuestionID string
	SlotID     string
}

func ExecuteCreateQuestionTransaction(ctx context.Context, db Beginner, fn func(*sql.Tx) (CreateQuestionTxResult, error)) (CreateQuestionTxResult, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return CreateQuestionTxResult{}, err
	}
	defer tx.Rollback()
	result, err := fn(tx)
	if err != nil {
		return CreateQuestionTxResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return CreateQuestionTxResult{}, err
	}
	return result, nil
}

type CreateQuestionRow struct {
	TenantID        string
	ExamID          string
	SectionID       string
	QuestionType    string
	Content         string
	Explanation     string
	CorrectAnswer   string
	Rubric          string
	Points          float64
	SortOrder       int
	ScoringMode     string
	WrongPenaltyPct *float64
	ShuffleOpts     *bool
	ContentHash     string
	ContentNorm     string
	CreatedBy       string
	BlueprintSlotID string
	StimulusID      string
	GroupID         string
}

func QuestionContentExists(ctx context.Context, db Queryer, examID, contentHash string) bool {
	if contentHash == "" {
		return false
	}
	var exists bool
	_ = db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM exam_questions WHERE exam_id = $1 AND content_hash = $2)`,
		examID, contentHash,
	).Scan(&exists)
	return exists
}

func InsertQuestion(ctx context.Context, tx Queryer, p CreateQuestionRow) (string, error) {
	var id string
	err := tx.QueryRowContext(ctx, `
		INSERT INTO exam_questions (
		    tenant_id, exam_id, section_id, question_type, content, explanation,
		    correct_answer, rubric, points, sort_order, scoring_mode,
		    wrong_penalty_pct, shuffle_options_override, content_hash, content_normalized, created_by,
		    blueprint_slot_id, stimulus_id, group_id
		) VALUES (
		    $1, $2, NULLIF($3,'')::uuid, $4, $5, NULLIF($6,''),
		    NULLIF($7,''), NULLIF($8,'')::jsonb, $9, $10, $11,
		    $12, $13, NULLIF($14,''), NULLIF($15,''), $16,
		    NULLIF($17,'')::uuid, NULLIF($18,'')::uuid, NULLIF($19,'')::uuid
		) RETURNING id`,
		p.TenantID, p.ExamID, p.SectionID, p.QuestionType, p.Content, p.Explanation,
		p.CorrectAnswer, p.Rubric, p.Points, p.SortOrder, p.ScoringMode,
		p.WrongPenaltyPct, p.ShuffleOpts, p.ContentHash, p.ContentNorm, p.CreatedBy,
		p.BlueprintSlotID, p.StimulusID, p.GroupID,
	).Scan(&id)
	return id, err
}

func ClearOtherQuestionSlotLinks(ctx context.Context, tx Execer, slotID, questionID string) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE exam_questions SET blueprint_slot_id = NULL
		  WHERE blueprint_slot_id = $1 AND id <> $2`,
		slotID, questionID,
	)
	return err
}

func InsertQuestionOptions(ctx context.Context, tx Execer, tenantID, questionID string, options []OptionReplacement) error {
	for i, opt := range options {
		order := opt.SortOrder
		if order == 0 {
			order = i
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO exam_question_options
			    (tenant_id, question_id, content, is_correct, sort_order, points_weight)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			tenantID, questionID, opt.Content, opt.IsCorrect, order, opt.PointsWeight,
		)
		if err != nil {
			return err
		}
	}
	return nil
}
