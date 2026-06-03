package agentruntime

import "context"

func CancelPendingActionForUser(ctx context.Context, db Execer, actionID, userID string) error {
	_, err := db.ExecContext(ctx, `UPDATE ai_pending_actions SET status = 'cancelled' WHERE id = $1 AND user_id = $2 AND status = 'pending'`, actionID, userID)
	return err
}
