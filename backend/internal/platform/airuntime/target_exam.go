package airuntime

import (
	"context"
	"database/sql"
)

// LoadSessionTargetExam returns the session's active target exam id (the exam a
// kisi-kisi will be saved to), or "" if none is set. Scoped to the owning user.
func LoadSessionTargetExam(ctx context.Context, db Queryer, sessionID, userID string) (string, error) {
	var target sql.NullString
	err := db.QueryRowContext(ctx,
		`SELECT ai_target_exam_id::text FROM ai_sessions WHERE id=$1 AND user_id=$2`,
		sessionID, userID,
	).Scan(&target)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !target.Valid {
		return "", nil
	}
	return target.String, nil
}

// SaveSessionTargetExam records the active target exam for a session so later
// save/update/delete tool calls don't need the LLM to transcribe an exam UUID.
func SaveSessionTargetExam(ctx context.Context, db Execer, sessionID, userID, examID string) error {
	_, err := db.ExecContext(ctx,
		`UPDATE ai_sessions SET ai_target_exam_id=NULLIF($1,'')::uuid WHERE id=$2 AND user_id=$3`,
		examID, sessionID, userID,
	)
	return err
}
