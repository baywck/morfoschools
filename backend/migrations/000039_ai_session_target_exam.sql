-- 000039_ai_session_target_exam.sql
-- Per-session "active target exam" for the AI agent's kisi-kisi save flow.
--
-- The agent resolves which exam a kisi-kisi is saved to via find_exams /
-- create_exam and records the exam id here, so subsequent save/update/delete
-- tool calls never require the LLM to transcribe an exam UUID (which proved
-- unreliable). Cleared automatically if the exam is deleted.

ALTER TABLE ai_sessions
    ADD COLUMN IF NOT EXISTS ai_target_exam_id UUID
        REFERENCES exams(id) ON DELETE SET NULL;
