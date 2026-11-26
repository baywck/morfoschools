-- 000046_ai_session_target_course_program.sql
-- Session save-targets for the course-builder and program-builder agents,
-- mirroring ai_target_exam_id (000039): the model never transcribes UUIDs —
-- find_*/create_* tools pin the target here.

ALTER TABLE ai_sessions
    ADD COLUMN IF NOT EXISTS ai_target_course_id  UUID REFERENCES courses(id)  ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS ai_target_program_id UUID REFERENCES programs(id) ON DELETE SET NULL;
