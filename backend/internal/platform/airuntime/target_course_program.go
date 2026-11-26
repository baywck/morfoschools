package airuntime

import (
	"context"
	"database/sql"
)

// Session save-targets for the course/program builder agents — same contract
// as target_exam.go: the target is what mutating tools operate on so the LLM
// never has to transcribe a UUID. Column names are compile-time constants
// (never caller input) so the fmt-free string concat below is safe.

const (
	targetCourseColumn  = "ai_target_course_id"
	targetProgramColumn = "ai_target_program_id"
)

func loadSessionTarget(ctx context.Context, db Queryer, column, sessionID, userID string) (string, error) {
	var target sql.NullString
	err := db.QueryRowContext(ctx,
		`SELECT `+column+`::text FROM ai_sessions WHERE id=$1 AND user_id=$2`,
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

func saveSessionTarget(ctx context.Context, db Execer, column, sessionID, userID, entityID string) error {
	_, err := db.ExecContext(ctx,
		`UPDATE ai_sessions SET `+column+`=NULLIF($1,'')::uuid WHERE id=$2 AND user_id=$3`,
		entityID, sessionID, userID,
	)
	return err
}

func LoadSessionTargetCourse(ctx context.Context, db Queryer, sessionID, userID string) (string, error) {
	return loadSessionTarget(ctx, db, targetCourseColumn, sessionID, userID)
}

func SaveSessionTargetCourse(ctx context.Context, db Execer, sessionID, userID, courseID string) error {
	return saveSessionTarget(ctx, db, targetCourseColumn, sessionID, userID, courseID)
}

func LoadSessionTargetProgram(ctx context.Context, db Queryer, sessionID, userID string) (string, error) {
	return loadSessionTarget(ctx, db, targetProgramColumn, sessionID, userID)
}

func SaveSessionTargetProgram(ctx context.Context, db Execer, sessionID, userID, programID string) error {
	return saveSessionTarget(ctx, db, targetProgramColumn, sessionID, userID, programID)
}
