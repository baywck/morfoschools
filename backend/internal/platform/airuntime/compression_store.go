package airuntime

import "context"

type CompressionStore struct {
	queryer Queryer
	execer  Execer
}

type CompressedContextRow struct {
	Content          string `json:"content"`
	PreviousContent  string `json:"previousContent"`
	LastError        string `json:"lastError"`
	ThroughMessageID string `json:"throughMessageId"`
	UpdatedAt        string `json:"updatedAt"`
}

func NewCompressionStore(store Store) CompressionStore {
	return CompressionStore{queryer: store, execer: store}
}

func (s CompressionStore) Load(ctx context.Context, sessionID, userID string) (CompressedContextRow, error) {
	return loadCompressedContext(ctx, s.queryer, sessionID, userID)
}

func (s CompressionStore) Save(ctx context.Context, sessionID, userID, content, throughMessageID string) (bool, error) {
	return saveCompressedContext(ctx, s.execer, sessionID, userID, content, throughMessageID)
}

func (s CompressionStore) RecordError(ctx context.Context, sessionID, userID, message string) error {
	return recordCompressionError(ctx, s.execer, sessionID, userID, message)
}

func (s CompressionStore) CountUncompressed(ctx context.Context, sessionID, userID, throughMessageID string) (int, error) {
	return countUncompressedMessages(ctx, s.queryer, sessionID, userID, throughMessageID)
}

func (s CompressionStore) LoadMessages(ctx context.Context, sessionID, userID, afterMessageID string, maxMessages int) ([]MessageRow, error) {
	return loadMessagesForCompression(ctx, s.queryer, sessionID, userID, afterMessageID, maxMessages)
}

func (s CompressionStore) LoadRecentForPrompt(ctx context.Context, sessionID, userID string, hardMaxMessages int) ([]MessageRow, error) {
	return loadRecentMessagesForPrompt(ctx, s.queryer, sessionID, userID, hardMaxMessages)
}

func LoadCompressedContext(ctx context.Context, db Queryer, sessionID, userID string) (CompressedContextRow, error) {
	return loadCompressedContext(ctx, db, sessionID, userID)
}

func SaveCompressedContext(ctx context.Context, db Execer, sessionID, userID, content, throughMessageID string) (bool, error) {
	return saveCompressedContext(ctx, db, sessionID, userID, content, throughMessageID)
}

func RecordCompressionError(ctx context.Context, db Execer, sessionID, userID, message string) error {
	return recordCompressionError(ctx, db, sessionID, userID, message)
}

func CountUncompressedMessagesForUser(ctx context.Context, db Queryer, sessionID, userID, throughMessageID string) (int, error) {
	return countUncompressedMessages(ctx, db, sessionID, userID, throughMessageID)
}

func LoadMessagesForCompression(ctx context.Context, db RowQueryer, sessionID, userID, afterMessageID string, maxMessages int) ([]MessageRow, error) {
	return loadMessagesForCompression(ctx, db, sessionID, userID, afterMessageID, maxMessages)
}

func LoadRecentMessagesForPrompt(ctx context.Context, db RowQueryer, sessionID, userID string, hardMaxMessages int) ([]MessageRow, error) {
	return loadRecentMessagesForPrompt(ctx, db, sessionID, userID, hardMaxMessages)
}

func loadCompressedContext(ctx context.Context, db Queryer, sessionID, userID string) (CompressedContextRow, error) {
	var row CompressedContextRow
	err := db.QueryRowContext(ctx, `
		SELECT COALESCE(compressed_context, ''),
		       COALESCE(compressed_context_prev, ''),
		       COALESCE(compressed_context_last_error, ''),
		       COALESCE(compressed_through_message_id::text, ''),
		       COALESCE(compressed_context_updated_at::text, '')
		  FROM ai_sessions
		 WHERE id = $1 AND user_id = $2`, sessionID, userID,
	).Scan(&row.Content, &row.PreviousContent, &row.LastError, &row.ThroughMessageID, &row.UpdatedAt)
	return row, err
}

func saveCompressedContext(ctx context.Context, db Execer, sessionID, userID, content, throughMessageID string) (bool, error) {
	res, err := db.ExecContext(ctx, `
		UPDATE ai_sessions s
		   SET compressed_context_prev = compressed_context,
		       compressed_context = $1,
		       compressed_context_updated_at = now(),
		       compressed_context_last_error = '',
		       compressed_through_message_id = target.id
		  FROM ai_messages target
		 WHERE s.id = $3
		   AND s.user_id = $4
		   AND target.id = $2::uuid
		   AND target.session_id = s.id
		   AND (
		       s.compressed_through_message_id IS NULL
		       OR target.append_seq >= COALESCE((
		           SELECT current_marker.append_seq
		             FROM ai_messages current_marker
		            WHERE current_marker.id = s.compressed_through_message_id
		       ), 0)
		   )`, content, throughMessageID, sessionID, userID,
	)
	if err != nil {
		return false, err
	}
	rows, _ := res.RowsAffected()
	return rows > 0, nil
}

func recordCompressionError(ctx context.Context, db Execer, sessionID, userID, message string) error {
	_, err := db.ExecContext(ctx, `
		UPDATE ai_sessions
		   SET compressed_context_last_error = $1
		 WHERE id = $2 AND user_id = $3`, message, sessionID, userID,
	)
	return err
}

func countUncompressedMessages(ctx context.Context, db Queryer, sessionID, userID, throughMessageID string) (int, error) {
	var count int
	if throughMessageID == "" {
		err := db.QueryRowContext(ctx, `
			SELECT COUNT(*)
			  FROM ai_messages m
			  JOIN ai_sessions session ON session.id = m.session_id
			 WHERE m.session_id = $1
			   AND session.user_id = $2
			   AND m.role IN ('user', 'assistant')`, sessionID, userID,
		).Scan(&count)
		return count, err
	}
	err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		  FROM ai_messages m
		  JOIN ai_sessions session ON session.id = m.session_id
		  JOIN ai_messages marker ON marker.id = $3::uuid
		 WHERE m.session_id = $1
		   AND session.user_id = $2
		   AND marker.session_id = session.id
		   AND m.role IN ('user', 'assistant')
		   AND m.append_seq > marker.append_seq`, sessionID, userID, throughMessageID,
	).Scan(&count)
	return count, err
}

func loadMessagesForCompression(ctx context.Context, db RowQueryer, sessionID, userID, afterMessageID string, maxMessages int) ([]MessageRow, error) {
	if maxMessages <= 0 {
		maxMessages = 200
	}
	if afterMessageID == "" {
		return scanMessageRows(ctx, db, `
			SELECT m.id::text, m.role, m.content, m.created_at::text, m.append_seq
			  FROM ai_messages m
			  JOIN ai_sessions session ON session.id = m.session_id
			 WHERE m.session_id = $1
			   AND session.user_id = $2
			   AND m.role IN ('user', 'assistant')
			 ORDER BY m.append_seq ASC
			 LIMIT $3`, sessionID, userID, maxMessages)
	}
	return scanMessageRows(ctx, db, `
		SELECT m.id::text, m.role, m.content, m.created_at::text, m.append_seq
		  FROM ai_messages m
		  JOIN ai_sessions session ON session.id = m.session_id
		  JOIN ai_messages marker ON marker.id = $3::uuid
		 WHERE m.session_id = $1
		   AND session.user_id = $2
		   AND marker.session_id = session.id
		   AND m.role IN ('user', 'assistant')
		   AND m.append_seq > marker.append_seq
		 ORDER BY m.append_seq ASC
		 LIMIT $4`, sessionID, userID, afterMessageID, maxMessages)
}

func loadRecentMessagesForPrompt(ctx context.Context, db RowQueryer, sessionID, userID string, hardMaxMessages int) ([]MessageRow, error) {
	if hardMaxMessages <= 0 {
		hardMaxMessages = 120
	}
	return scanMessageRows(ctx, db, `
		SELECT recent.id, recent.role, recent.content, recent.created_at, recent.append_seq
		  FROM (
		      SELECT m.id::text, m.role, m.content, m.created_at::text, m.append_seq
		        FROM ai_messages m
		        JOIN ai_sessions session ON session.id = m.session_id
		       WHERE m.session_id = $1
		         AND session.user_id = $2
		         AND m.role IN ('user', 'assistant')
		       ORDER BY m.append_seq DESC
		       LIMIT $3
		  ) recent
		 ORDER BY recent.append_seq ASC`, sessionID, userID, hardMaxMessages)
}

func scanMessageRows(ctx context.Context, db RowQueryer, query string, args ...any) ([]MessageRow, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := []MessageRow{}
	for rows.Next() {
		var m MessageRow
		if err := rows.Scan(&m.ID, &m.Role, &m.Content, &m.CreatedAt, &m.AppendSeq); err != nil {
			return nil, err
		}
		messages = append(messages, m)
	}
	return messages, rows.Err()
}
