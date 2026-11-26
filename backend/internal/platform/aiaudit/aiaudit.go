// Package aiaudit is the shared audit primitive for AI-agent mutations.
// Every LLM-selected write across modules records one audit_events row with
// actor_type='ai_agent' inside the mutating transaction. The struct carries
// no inferred intent: values come from typed tool/runtime context only.
package aiaudit

import (
	"context"
	"database/sql"
	"encoding/json"
)

// Execer is the minimal write surface (satisfied by *sql.Tx and *sql.DB).
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Audit identifies one LLM-selected, authenticated mutation.
type Audit struct {
	TenantID   string
	ActorID    string
	SessionID  string
	ToolCallID string
	RequestID  string
}

// Insert writes the domain audit row for one AI mutation. Call it inside the
// same transaction as the mutation so the trail cannot outlive a rollback.
func Insert(ctx context.Context, tx Execer, a Audit, action, resourceType, resourceID string) error {
	metadata, _ := json.Marshal(map[string]string{"sessionId": a.SessionID, "toolCallId": a.ToolCallID})
	_, err := tx.ExecContext(ctx, `
		INSERT INTO audit_events (tenant_id, actor_id, actor_type, action, resource_type, resource_id, metadata, request_id)
		VALUES (NULLIF($1, '')::uuid, $2, 'ai_agent', $3, $4, $5, $6::jsonb, NULLIF($7, ''))`,
		a.TenantID, a.ActorID, action, resourceType, resourceID, string(metadata), a.RequestID)
	return err
}
