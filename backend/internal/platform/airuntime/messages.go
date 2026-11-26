package airuntime

import (
	"context"
)

type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Close() error
	Err() error
}

type RowQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (Rows, error)
}

type MessageRow struct {
	ID        string `json:"id,omitempty"`
	Role      string `json:"role"`
	Content   string `json:"content"`
	CreatedAt string `json:"createdAt,omitempty"`
	AppendSeq int64  `json:"appendSeq,omitempty"`
}

func AppendMessageReturningID(ctx context.Context, db Queryer, sessionID, role, content string, tokens int) (string, error) {
	var id string
	err := db.QueryRowContext(ctx, `INSERT INTO ai_messages (session_id, role, content, tokens_used) VALUES ($1, $2, $3, $4) RETURNING id::text`, sessionID, role, content, tokens).Scan(&id)
	return id, err
}

func LoadSessionMessagesForUser(ctx context.Context, db RowQueryer, sessionID, userID string) ([]MessageRow, error) {
	return scanMessageRows(ctx, db, `
		SELECT m.id::text, m.role, m.content, m.created_at::text, m.append_seq
		  FROM ai_messages m
		  JOIN ai_sessions s ON s.id = m.session_id
		 WHERE m.session_id = $1
		   AND s.user_id = $2
		   AND m.role IN ('user', 'assistant')
		 ORDER BY m.append_seq ASC`, sessionID, userID)
}
