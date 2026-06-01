package exams

import "context"

func LoadExamUsesKisiKisi(ctx context.Context, db Queryer, tenantID, examID string) (bool, error) {
	var uses bool
	err := db.QueryRowContext(ctx,
		`SELECT uses_kisi_kisi FROM exams WHERE id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&uses)
	if err != nil {
		return false, err
	}
	return uses, nil
}

func QuestionHasBlueprintSlot(ctx context.Context, db Queryer, questionID string) bool {
	var has bool
	_ = db.QueryRowContext(ctx, `SELECT blueprint_slot_id IS NOT NULL FROM exam_questions WHERE id=$1`, questionID).Scan(&has)
	return has
}
