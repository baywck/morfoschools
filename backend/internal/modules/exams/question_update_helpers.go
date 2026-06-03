package exams

import (
	"context"
	"database/sql"
)

type UpdateQuestionTxResult struct {
	SlotID      string
	SlotUpdated bool
}

func ExecuteUpdateQuestionTransaction(ctx context.Context, db Beginner, fn func(*sql.Tx) (UpdateQuestionTxResult, error)) (UpdateQuestionTxResult, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return UpdateQuestionTxResult{}, err
	}
	defer tx.Rollback()
	result, err := fn(tx)
	if err != nil {
		return UpdateQuestionTxResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return UpdateQuestionTxResult{}, err
	}
	return result, nil
}

type QuestionStimulusGroupState struct {
	StimulusID sql.NullString
	GroupID    sql.NullString
}

type QuestionState struct {
	Type        string
	Content     string
	ScoringMode string
}

func LoadQuestionStimulusGroup(ctx context.Context, db Queryer, tenantID, questionID string) (QuestionStimulusGroupState, error) {
	var state QuestionStimulusGroupState
	err := db.QueryRowContext(ctx,
		`SELECT stimulus_id::text, group_id::text FROM exam_questions
		  WHERE id = $1 AND tenant_id = $2`,
		questionID, tenantID,
	).Scan(&state.StimulusID, &state.GroupID)
	return state, err
}

func LoadQuestionState(ctx context.Context, db Queryer, tenantID, questionID string) (QuestionState, error) {
	var state QuestionState
	err := db.QueryRowContext(ctx,
		`SELECT question_type, content, scoring_mode FROM exam_questions
		  WHERE id = $1 AND tenant_id = $2`,
		questionID, tenantID,
	).Scan(&state.Type, &state.Content, &state.ScoringMode)
	return state, err
}

func LoadQuestionSlotID(ctx context.Context, db Queryer, tenantID, questionID string) (sql.NullString, error) {
	var slotID sql.NullString
	err := db.QueryRowContext(ctx,
		`SELECT blueprint_slot_id::text FROM exam_questions
		  WHERE id = $1 AND tenant_id = $2`,
		questionID, tenantID,
	).Scan(&slotID)
	return slotID, err
}

func ResolveQuestionSlotID(ctx context.Context, db Queryer, tenantID, questionID string, requestedSlotID *string) string {
	if requestedSlotID != nil && *requestedSlotID != "" {
		return *requestedSlotID
	}
	curSlot, err := LoadQuestionSlotID(ctx, db, tenantID, questionID)
	if err == nil && curSlot.Valid {
		return curSlot.String
	}
	return ""
}

func ExecuteQuestionUpdate(ctx context.Context, tx Execer, query string, args ...any) error {
	if query == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, query, args...)
	return err
}
