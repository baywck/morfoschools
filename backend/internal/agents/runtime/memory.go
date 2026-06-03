package agentruntime

import (
	"context"
	"database/sql"
)

func LoadSessionMemoryJSON(ctx context.Context, db Store, tenantID, sessionID, scopeKey string) ([]byte, error) {
	var raw []byte
	err := db.QueryRowContext(ctx, `SELECT memory_json FROM agent_session_memory WHERE session_id=$1`, sessionID).Scan(&raw)
	if err == sql.ErrNoRows {
		_, _ = db.ExecContext(ctx, `INSERT INTO agent_session_memory (session_id, tenant_id, scope_key, memory_json) VALUES ($1,$2,$3,'{}'::jsonb) ON CONFLICT (session_id) DO NOTHING`, sessionID, tenantID, scopeKey)
		return nil, nil
	}
	return raw, err
}

func SaveSessionMemoryJSON(ctx context.Context, db Execer, tenantID, sessionID, scopeKey string, memoryJSON []byte) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO agent_session_memory (session_id, tenant_id, scope_key, memory_json, updated_at)
		VALUES ($1,$2,$3,$4::jsonb,now())
		ON CONFLICT (session_id) DO UPDATE SET memory_json=EXCLUDED.memory_json, updated_at=now(), scope_key=EXCLUDED.scope_key
	`, sessionID, tenantID, scopeKey, string(memoryJSON))
	return err
}
