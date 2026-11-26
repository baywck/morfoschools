-- 000045_lesson_read_through.sql
-- New completion mode: read_through — student must scroll through the whole
-- document naturally (per-page dwell tracked client-side in the portal PDF
-- reader). PDF-only; enforced at publish time.

ALTER TABLE course_lessons DROP CONSTRAINT IF EXISTS course_lessons_completion_mode_check;
ALTER TABLE course_lessons ADD CONSTRAINT course_lessons_completion_mode_check
    CHECK (completion_mode IN ('manual', 'timer', 'video_end', 'read_through'));
