package exams

import "context"

type OptionReplacement struct {
	Content      string
	IsCorrect    bool
	SortOrder    int
	PointsWeight *float64
}

func OptionReplacementsFromQuestionOptions(options []QuestionOption) []OptionReplacement {
	out := make([]OptionReplacement, 0, len(options))
	for _, opt := range options {
		out = append(out, OptionReplacement{Content: opt.Content, IsCorrect: opt.IsCorrect, SortOrder: opt.SortOrder, PointsWeight: opt.PointsWeight})
	}
	return out
}

func ReplaceQuestionOptions(ctx context.Context, tx Execer, tenantID, questionID string, options []OptionReplacement) error {
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM exam_question_options WHERE question_id = $1 AND tenant_id = $2`,
		questionID, tenantID,
	); err != nil {
		return err
	}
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
