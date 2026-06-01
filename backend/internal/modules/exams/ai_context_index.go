package exams

import (
	"context"
	"database/sql"
	"strings"
)

func MarkStimulusParentExamAIContextStale(ctx context.Context, db QueryerExecer, tenantID, stimulusID string) {
	var examID sql.NullString
	_ = db.QueryRowContext(ctx, `SELECT parent_exam_id::text FROM stimuli WHERE id=$1 AND tenant_id=$2`, stimulusID, tenantID).Scan(&examID)
	if examID.Valid && examID.String != "" {
		MarkExamAIContextStale(ctx, db, tenantID, examID.String)
	}
}

func MarkExamAIContextStale(ctx context.Context, db Execer, tenantID, examID string) {
	if strings.TrimSpace(examID) == "" {
		return
	}
	_, _ = db.ExecContext(ctx, `
		UPDATE exam_ai_context_indexes
		   SET stale=true, updated_at=now()
		 WHERE tenant_id=$1 AND exam_id=$2`, tenantID, examID)
}

type QueryerExecer interface {
	Queryer
	Execer
}
