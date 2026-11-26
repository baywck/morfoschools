package programs

import (
	"context"
	"database/sql"
)

// OutcomeExecer is the write surface the outcome recompute needs. It is an
// interface so both a *sql.Tx (the only caller today) and a *sql.DB satisfy it.
type OutcomeExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// RecomputeStudentOutcomes rolls per-item progress up into the enrollment.
// An enrollment is completed/passed exactly when every REQUIRED item in the
// program has terminal, passing progress — Programs own composition and
// requiredness, while Courses and Exams own the item outcomes feeding this.
//
// Lives here rather than in courses or exams because it writes
// program_enrollments; both of those modules call it after projecting their
// own terminal outcome.
func RecomputeStudentOutcomes(ctx context.Context, db OutcomeExecer, tenantID, studentID string) error {
	_, err := db.ExecContext(ctx, `
		UPDATE program_enrollments e
		SET started_at = COALESCE(e.started_at, now()),
		    status = CASE WHEN NOT EXISTS (
		      SELECT 1 FROM program_items pi
		      WHERE pi.program_id = e.program_id AND pi.is_required
		        AND `+ItemIsLiveCondition+`
		        AND NOT EXISTS (
		          SELECT 1 FROM program_item_progress pip
		          WHERE pip.enrollment_id = e.id AND pip.program_item_id = pi.id
		            AND pip.status = 'completed' AND pip.result IN ('passed','exempted','overridden')
		        )
		    ) THEN 'completed' ELSE e.status END,
		    result = CASE WHEN NOT EXISTS (
		      SELECT 1 FROM program_items pi
		      WHERE pi.program_id = e.program_id AND pi.is_required
		        AND `+ItemIsLiveCondition+`
		        AND NOT EXISTS (
		          SELECT 1 FROM program_item_progress pip
		          WHERE pip.enrollment_id = e.id AND pip.program_item_id = pi.id
		            AND pip.status = 'completed' AND pip.result IN ('passed','exempted','overridden')
		        )
		    ) THEN 'passed' ELSE e.result END,
		    completed_at = CASE WHEN NOT EXISTS (
		      SELECT 1 FROM program_items pi
		      WHERE pi.program_id = e.program_id AND pi.is_required
		        AND `+ItemIsLiveCondition+`
		        AND NOT EXISTS (SELECT 1 FROM program_item_progress pip WHERE pip.enrollment_id=e.id AND pip.program_item_id=pi.id AND pip.status='completed' AND pip.result IN ('passed','exempted','overridden'))
		    ) THEN COALESCE(e.completed_at, now()) ELSE e.completed_at END
		WHERE e.tenant_id = $1 AND e.student_id = $2 AND e.status IN ('active','completed')
		  AND EXISTS (SELECT 1 FROM program_item_progress pip WHERE pip.enrollment_id = e.id)`, tenantID, studentID)
	return err
}
