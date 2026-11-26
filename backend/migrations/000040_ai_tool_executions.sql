-- Durable idempotency and lifecycle record for LLM-selected tool calls.
-- Tool selection remains entirely model-driven; this table records deterministic execution facts.
CREATE TABLE IF NOT EXISTS ai_tool_executions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id),
    user_id UUID NOT NULL REFERENCES users(id),
    session_id UUID NOT NULL REFERENCES ai_sessions(id) ON DELETE CASCADE,
    tool_call_id TEXT NOT NULL,
    tool_name TEXT NOT NULL,
    arguments_hash TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('executing', 'executed', 'rejected', 'failed')),
    result_content TEXT,
    error_code TEXT,
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_ai_tool_execution_identity
    ON ai_tool_executions (tenant_id, user_id, session_id, tool_call_id, tool_name)
    NULLS NOT DISTINCT;

CREATE INDEX IF NOT EXISTS idx_ai_tool_executions_session
    ON ai_tool_executions (session_id, started_at DESC);
