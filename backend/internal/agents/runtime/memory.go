package agentruntime

import (
	"context"
	"database/sql"
)

func LoadSessionMemoryJSON(ctx context.Context, db Store, tenantID, sessionID, scopeKey string) ([]byte, error) {
	var raw []byte
	err := db.QueryRowContext(ctx, `
		SELECT m.memory_json
		  FROM agent_session_memory m
		  JOIN ai_sessions s ON s.id = m.session_id
		 WHERE m.session_id=$1
		   AND m.tenant_id::text=$2
		   AND m.scope_key=$3
		   AND COALESCE(s.tenant_id::text,'')=$2
		   AND s.scope_key=$3`, sessionID, tenantID, scopeKey).Scan(&raw)
	if err == sql.ErrNoRows {
		_, _ = db.ExecContext(ctx, `
			INSERT INTO agent_session_memory (session_id, tenant_id, scope_key, memory_json)
			SELECT id, tenant_id, scope_key, '{}'::jsonb
			  FROM ai_sessions
			 WHERE id=$1 AND COALESCE(tenant_id::text,'')=$2 AND scope_key=$3
			ON CONFLICT (session_id) DO NOTHING`, sessionID, tenantID, scopeKey)
		return nil, nil
	}
	return raw, err
}

func SaveSessionMemoryJSON(ctx context.Context, db Execer, tenantID, sessionID, scopeKey string, memoryJSON []byte) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO agent_session_memory (session_id, tenant_id, scope_key, memory_json, updated_at)
		SELECT id, tenant_id, scope_key, $4::jsonb, now()
		  FROM ai_sessions
		 WHERE id=$1 AND COALESCE(tenant_id::text,'')=$2 AND scope_key=$3
		ON CONFLICT (session_id) DO UPDATE
		SET memory_json=EXCLUDED.memory_json, updated_at=now()
		WHERE agent_session_memory.tenant_id=EXCLUDED.tenant_id
		  AND agent_session_memory.scope_key=EXCLUDED.scope_key
	`, sessionID, tenantID, scopeKey, string(memoryJSON))
	return err
}
