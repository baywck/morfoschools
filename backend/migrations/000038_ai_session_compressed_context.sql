ALTER TABLE ai_sessions
  ADD COLUMN IF NOT EXISTS compressed_context TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS compressed_context_updated_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS compressed_through_message_id UUID REFERENCES ai_messages(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS compressed_context_prev TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS compressed_context_last_error TEXT NOT NULL DEFAULT '';

-- Operational append order for transcript coverage. UUID primary keys and
-- created_at timestamps are not sufficient as a monotonic compression marker.
ALTER TABLE ai_messages
  ADD COLUMN IF NOT EXISTS append_seq BIGINT;

CREATE SEQUENCE IF NOT EXISTS ai_messages_append_seq_seq AS BIGINT;

WITH base AS (
  SELECT COALESCE(MAX(append_seq), 0) AS max_seq FROM ai_messages
), ordered AS (
  SELECT m.id, base.max_seq + ROW_NUMBER() OVER (ORDER BY m.created_at ASC, m.id ASC) AS assigned_seq
    FROM ai_messages m
    CROSS JOIN base
   WHERE m.append_seq IS NULL
)
UPDATE ai_messages m
   SET append_seq = ordered.assigned_seq
  FROM ordered
 WHERE m.id = ordered.id;

SELECT setval(
  'ai_messages_append_seq_seq',
  COALESCE((SELECT MAX(append_seq) FROM ai_messages), 0) + 1,
  false
);

ALTER TABLE ai_messages
  ALTER COLUMN append_seq SET DEFAULT nextval('ai_messages_append_seq_seq'),
  ALTER COLUMN append_seq SET NOT NULL;

ALTER SEQUENCE ai_messages_append_seq_seq OWNED BY ai_messages.append_seq;

CREATE UNIQUE INDEX IF NOT EXISTS idx_ai_messages_append_seq
  ON ai_messages(append_seq);

CREATE INDEX IF NOT EXISTS idx_ai_sessions_compressed_through_message
  ON ai_sessions(compressed_through_message_id);

CREATE INDEX IF NOT EXISTS idx_ai_messages_session_append_seq
  ON ai_messages(session_id, append_seq);
