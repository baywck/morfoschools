package agentruntime

import (
	"context"
	"strings"
)

type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Close() error
}

type RowQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (Rows, error)
}

type MessageRow struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	CreatedAt string `json:"createdAt,omitempty"`
}

func AppendMessage(ctx context.Context, db Execer, sessionID, role, content string, tokens int) error {
	_, err := db.ExecContext(ctx, `INSERT INTO ai_messages (session_id, role, content, tokens_used) VALUES ($1, $2, $3, $4)`, sessionID, role, content, tokens)
	return err
}

func LoadRecentMessages(ctx context.Context, db RowQueryer, sessionID string, limit int) ([]MessageRow, error) {
	rows, err := db.QueryContext(ctx, `SELECT role, content FROM ai_messages WHERE session_id=$1 AND role IN ('user','assistant') ORDER BY created_at DESC LIMIT $2`, sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var messages []MessageRow
	for rows.Next() {
		var m MessageRow
		if err := rows.Scan(&m.Role, &m.Content); err == nil {
			messages = append(messages, m)
		}
	}
	return messages, nil
}

func LoadRecentMessagesForUser(ctx context.Context, db RowQueryer, sessionID, userID string, limit int) ([]MessageRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT m.role, m.content
		  FROM ai_messages m
		  JOIN ai_sessions s ON s.id = m.session_id
		 WHERE m.session_id=$1 AND s.user_id=$2 AND m.role IN ('user','assistant')
		 ORDER BY m.created_at DESC LIMIT $3`, sessionID, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var messages []MessageRow
	for rows.Next() {
		var m MessageRow
		if err := rows.Scan(&m.Role, &m.Content); err == nil {
			messages = append(messages, m)
		}
	}
	return messages, nil
}

func LoadRecentPlainContext(ctx context.Context, db RowQueryer, sessionID string, limit int) (string, error) {
	if sessionID == "" {
		return "", nil
	}
	parts, err := LoadRecentMessageContents(ctx, db, sessionID, limit)
	if err != nil {
		return "", err
	}
	return strings.Join(parts, "\n"), nil
}

func LoadRecentPlainContextForUser(ctx context.Context, db RowQueryer, sessionID, userID string, limit int) (string, error) {
	if sessionID == "" {
		return "", nil
	}
	parts, err := LoadRecentMessageContentsForUser(ctx, db, sessionID, userID, limit)
	if err != nil {
		return "", err
	}
	return strings.Join(parts, "\n"), nil
}

func LoadRecentMessageContents(ctx context.Context, db RowQueryer, sessionID string, limit int) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT content FROM ai_messages WHERE session_id=$1 ORDER BY created_at DESC LIMIT $2`, sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	contents := []string{}
	for rows.Next() {
		var content string
		if err := rows.Scan(&content); err == nil {
			contents = append(contents, content)
		}
	}
	return contents, nil
}

func LoadRecentMessageContentsForUser(ctx context.Context, db RowQueryer, sessionID, userID string, limit int) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT m.content
		  FROM ai_messages m
		  JOIN ai_sessions s ON s.id = m.session_id
		 WHERE m.session_id=$1 AND s.user_id=$2
		 ORDER BY m.created_at DESC LIMIT $3`, sessionID, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	contents := []string{}
	for rows.Next() {
		var content string
		if err := rows.Scan(&content); err == nil {
			contents = append(contents, content)
		}
	}
	return contents, nil
}

func LoadSessionMessages(ctx context.Context, db RowQueryer, sessionID string) ([]MessageRow, error) {
	rows, err := db.QueryContext(ctx, `SELECT role, content, created_at FROM ai_messages WHERE session_id = $1 AND role IN ('user', 'assistant') ORDER BY created_at ASC`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := []MessageRow{}
	for rows.Next() {
		var m MessageRow
		if err := rows.Scan(&m.Role, &m.Content, &m.CreatedAt); err == nil {
			messages = append(messages, m)
		}
	}
	return messages, nil
}

func LoadSessionMessagesForUser(ctx context.Context, db RowQueryer, sessionID, userID string) ([]MessageRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT m.role, m.content, m.created_at
		  FROM ai_messages m
		  JOIN ai_sessions s ON s.id = m.session_id
		 WHERE m.session_id = $1 AND s.user_id = $2 AND m.role IN ('user', 'assistant')
		 ORDER BY m.created_at ASC`, sessionID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := []MessageRow{}
	for rows.Next() {
		var m MessageRow
		if err := rows.Scan(&m.Role, &m.Content, &m.CreatedAt); err == nil {
			messages = append(messages, m)
		}
	}
	return messages, nil
}
