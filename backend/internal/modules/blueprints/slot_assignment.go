package blueprints

import (
	"context"
	"database/sql"
	"errors"
)

var (
	ErrQuestionNotFound      = errors.New("question not found")
	ErrQuestionDifferentExam = errors.New("question belongs to a different exam")
)

func AssignQuestionToSlot(ctx context.Context, tx DBTX, examID, slotID string, questionID *string) error {
	if _, err := tx.ExecContext(ctx,
		`UPDATE exam_questions SET blueprint_slot_id = NULL WHERE blueprint_slot_id = $1`,
		slotID,
	); err != nil {
		return err
	}

	if questionID == nil || *questionID == "" {
		return nil
	}

	var questionExamID string
	if err := tx.QueryRowContext(ctx,
		`SELECT exam_id::text FROM exam_questions WHERE id = $1`, *questionID,
	).Scan(&questionExamID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrQuestionNotFound
		}
		return err
	}
	if questionExamID != examID {
		return ErrQuestionDifferentExam
	}

	_, err := tx.ExecContext(ctx,
		`UPDATE exam_questions SET blueprint_slot_id = $1 WHERE id = $2`,
		slotID, *questionID,
	)
	return err
}
