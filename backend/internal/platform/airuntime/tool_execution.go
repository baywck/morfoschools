package airuntime

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

var ErrToolExecutionInProgress = errors.New("tool execution already in progress")
var ErrToolCallConflict = errors.New("tool call id reused with different arguments")

type ToolExecutionKey struct {
	TenantID      string
	UserID        string
	SessionID     string
	ToolCallID    string
	ToolName      string
	RequestID     string
	ArgumentsHash string
}

type ToolExecutionRecord struct {
	ArgumentsHash string
	Status        string
	ResultContent string
	ErrorCode     string
}

type ToolExecutionStore struct{ db *sql.DB }

func NewToolExecutionStore(db *sql.DB) ToolExecutionStore { return ToolExecutionStore{db: db} }

func HashToolArguments(arguments string) string {
	sum := sha256.Sum256([]byte(arguments))
	return hex.EncodeToString(sum[:])
}

// Claim atomically reserves a model-emitted tool call. claimed=false means a
// prior execution exists and record contains its durable outcome.
func (s ToolExecutionStore) Claim(ctx context.Context, key ToolExecutionKey) (record ToolExecutionRecord, claimed bool, err error) {
	metadata, _ := json.Marshal(map[string]any{
		"sessionId": key.SessionID, "toolCallId": key.ToolCallID, "requestId": key.RequestID, "argumentsHash": key.ArgumentsHash,
	})
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return record, false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		INSERT INTO ai_tool_executions
		    (tenant_id, user_id, session_id, tool_call_id, tool_name, arguments_hash, status)
		VALUES (NULLIF($1, '')::uuid, $2, $3, $4, $5, $6, 'executing')
		ON CONFLICT (tenant_id, user_id, session_id, tool_call_id, tool_name) DO NOTHING`,
		key.TenantID, key.UserID, key.SessionID, key.ToolCallID, key.ToolName, key.ArgumentsHash)
	if err != nil {
		return record, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return record, false, err
	}
	if n == 1 {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO audit_events (tenant_id, actor_id, actor_type, action, resource_type, resource_id, metadata, request_id)
			VALUES (NULLIF($1, '')::uuid, $2, 'ai_agent', 'ai.tool.requested', 'ai_tool', $3, $4::jsonb, NULLIF($5, ''))`,
			key.TenantID, key.UserID, key.ToolName, string(metadata), key.RequestID)
		if err != nil {
			return record, false, err
		}
		if err = tx.Commit(); err != nil {
			return record, false, err
		}
		return ToolExecutionRecord{ArgumentsHash: key.ArgumentsHash, Status: "executing"}, true, nil
	}
	if err = tx.Commit(); err != nil {
		return record, false, err
	}
	err = s.db.QueryRowContext(ctx, `
		SELECT arguments_hash, status, COALESCE(result_content, ''), COALESCE(error_code, '')
		FROM ai_tool_executions
		WHERE tenant_id IS NOT DISTINCT FROM NULLIF($1, '')::uuid
		  AND user_id = $2 AND session_id = $3 AND tool_call_id = $4 AND tool_name = $5`,
		key.TenantID, key.UserID, key.SessionID, key.ToolCallID, key.ToolName,
	).Scan(&record.ArgumentsHash, &record.Status, &record.ResultContent, &record.ErrorCode)
	if err != nil {
		return record, false, err
	}
	// A row can be left 'executing' forever if the process crashed mid-call or
	// failed to record completion. Executions are short (DB work, sub-second),
	// so a claim much older than that is stale — take it over instead of
	// deadlocking this tool_call_id permanently. Takeover requires the same
	// arguments hash, so a genuine id-reuse conflict still surfaces.
	if record.Status == "executing" && record.ArgumentsHash == key.ArgumentsHash {
		res, takeErr := s.db.ExecContext(ctx, `
			UPDATE ai_tool_executions
			SET started_at = now()
			WHERE tenant_id IS NOT DISTINCT FROM NULLIF($1, '')::uuid
			  AND user_id = $2 AND session_id = $3 AND tool_call_id = $4 AND tool_name = $5
			  AND arguments_hash = $6 AND status = 'executing'
			  AND started_at < now() - interval '2 minutes'`,
			key.TenantID, key.UserID, key.SessionID, key.ToolCallID, key.ToolName, key.ArgumentsHash)
		if takeErr != nil {
			return record, false, takeErr
		}
		if n, _ := res.RowsAffected(); n == 1 {
			return ToolExecutionRecord{ArgumentsHash: key.ArgumentsHash, Status: "executing"}, true, nil
		}
	}
	return record, false, nil
}

func (s ToolExecutionStore) Complete(ctx context.Context, key ToolExecutionKey, status, resultContent, errorCode string) error {
	if status != "executed" && status != "rejected" && status != "failed" {
		return fmt.Errorf("invalid tool execution status %q", status)
	}
	metadata, _ := json.Marshal(map[string]any{
		"sessionId": key.SessionID, "toolCallId": key.ToolCallID, "requestId": key.RequestID,
		"argumentsHash": key.ArgumentsHash, "status": status, "errorCode": errorCode,
	})
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE ai_tool_executions
		SET status = $7, result_content = NULLIF($8, ''), error_code = NULLIF($9, ''), completed_at = now()
		WHERE tenant_id IS NOT DISTINCT FROM NULLIF($1, '')::uuid
		  AND user_id = $2 AND session_id = $3 AND tool_call_id = $4 AND tool_name = $5
		  AND arguments_hash = $6 AND status = 'executing'`,
		key.TenantID, key.UserID, key.SessionID, key.ToolCallID, key.ToolName, key.ArgumentsHash,
		status, resultContent, errorCode)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrToolCallConflict
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO audit_events (tenant_id, actor_id, actor_type, action, resource_type, resource_id, metadata, request_id)
		VALUES (NULLIF($1, '')::uuid, $2, 'ai_agent', $3, 'ai_tool', $4, $5::jsonb, NULLIF($6, ''))`,
		key.TenantID, key.UserID, "ai.tool."+status, key.ToolName, string(metadata), key.RequestID)
	if err != nil {
		return err
	}
	return tx.Commit()
}
