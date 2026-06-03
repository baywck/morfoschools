package agentruntime

import "context"

type MessageRow struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	CreatedAt string `json:"createdAt,omitempty"`
}

func AppendMessage(ctx context.Context, db Execer, sessionID, role, content string, tokens int) error {
	_, err := db.ExecContext(ctx, `INSERT INTO ai_messages (session_id, role, content, tokens_used) VALUES ($1, $2, $3, $4)`, sessionID, role, content, tokens)
	return err
}
