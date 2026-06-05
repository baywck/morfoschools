package agentruntime

import "context"

type SessionRow struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Summary      string `json:"summary"`
	MessageCount int    `json:"messageCount"`
	LastActiveAt string `json:"lastActiveAt"`
	ScopeKey     string `json:"scopeKey"`
}

func ResolveOrCreateSession(ctx context.Context, db Queryer, suppliedID, tenantID, userID, scopeKey string) (string, error) {
	if scopeKey == "" {
		scopeKey = "global"
	}
	if suppliedID != "" {
		var id string
		err := db.QueryRowContext(ctx,
			`SELECT id FROM ai_sessions WHERE id=$1 AND user_id=$2 AND scope_key=$3 AND COALESCE(tenant_id::text,'')=$4`,
			suppliedID, userID, scopeKey, tenantID,
		).Scan(&id)
		if err == nil && id != "" {
			return id, nil
		}
	}
	var id string
	title := "Chat"
	if len(scopeKey) >= len("exam:") && scopeKey[:len("exam:")] == "exam:" {
		title = "Exam chat"
	}
	err := db.QueryRowContext(ctx,
		`INSERT INTO ai_sessions (tenant_id, user_id, title, scope_key) VALUES (NULLIF($1,'')::uuid, $2, $3, $4) RETURNING id`,
		tenantID, userID, title, scopeKey,
	).Scan(&id)
	return id, err
}

func TouchSessionForTurn(ctx context.Context, db Execer, sessionID string) error {
	_, err := db.ExecContext(ctx, `UPDATE ai_sessions SET message_count = message_count + 2, last_active_at = now() WHERE id=$1`, sessionID)
	return err
}

func TouchSessionForUser(ctx context.Context, db Execer, sessionID, userID string) error {
	_, err := db.ExecContext(ctx, `UPDATE ai_sessions SET message_count = message_count + 2, last_active_at = now() WHERE id=$1 AND user_id=$2`, sessionID, userID)
	return err
}

func ListSessions(ctx context.Context, db RowQueryer, userID, scope string) ([]SessionRow, error) {
	var rows Rows
	var err error
	if scope != "" {
		rows, err = db.QueryContext(ctx,
			`SELECT id, COALESCE(title, ''), COALESCE(summary, ''), message_count, last_active_at, COALESCE(scope_key,'')
			   FROM ai_sessions
			  WHERE user_id = $1 AND scope_key = $2
			  ORDER BY last_active_at DESC LIMIT 20`,
			userID, scope,
		)
	} else {
		rows, err = db.QueryContext(ctx,
			`SELECT id, COALESCE(title, ''), COALESCE(summary, ''), message_count, last_active_at, COALESCE(scope_key,'')
			   FROM ai_sessions WHERE user_id = $1 ORDER BY last_active_at DESC LIMIT 20`,
			userID,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sessions := []SessionRow{}
	for rows.Next() {
		var s SessionRow
		if err := rows.Scan(&s.ID, &s.Title, &s.Summary, &s.MessageCount, &s.LastActiveAt, &s.ScopeKey); err == nil {
			sessions = append(sessions, s)
		}
	}
	return sessions, nil
}

func SessionBelongsToUser(ctx context.Context, db Queryer, sessionID, userID string) (bool, error) {
	var ownerID string
	err := db.QueryRowContext(ctx, `SELECT user_id FROM ai_sessions WHERE id = $1 AND user_id = $2`, sessionID, userID).Scan(&ownerID)
	if err != nil {
		return false, err
	}
	return ownerID == userID, nil
}

func DeleteSessionForUser(ctx context.Context, db Execer, sessionID, userID string) (bool, error) {
	res, err := db.ExecContext(ctx, `DELETE FROM ai_sessions WHERE id = $1 AND user_id = $2`, sessionID, userID)
	if err != nil {
		return false, err
	}
	rows, _ := res.RowsAffected()
	return rows > 0, nil
}

func LoadSessionScopeKey(ctx context.Context, db Queryer, sessionID string) (string, error) {
	var scopeKey string
	err := db.QueryRowContext(ctx, `SELECT scope_key FROM ai_sessions WHERE id=$1`, sessionID).Scan(&scopeKey)
	return scopeKey, err
}

func LoadSessionUserID(ctx context.Context, db Queryer, sessionID string) (string, error) {
	var userID string
	err := db.QueryRowContext(ctx, `SELECT user_id::text FROM ai_sessions WHERE id=$1`, sessionID).Scan(&userID)
	return userID, err
}
