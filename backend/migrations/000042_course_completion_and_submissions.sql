-- 000042_course_completion_and_submissions.sql
-- LearnDash-style lesson completion rules + assignment lesson submissions.

ALTER TABLE course_lessons
    ADD COLUMN IF NOT EXISTS completion_mode TEXT NOT NULL DEFAULT 'manual'
        CHECK (completion_mode IN ('manual', 'timer', 'video_end')),
    ADD COLUMN IF NOT EXISTS min_view_minutes INTEGER,
    ADD COLUMN IF NOT EXISTS hide_video_controls BOOLEAN NOT NULL DEFAULT false;

-- Widen content_type to include assignment lessons.
ALTER TABLE course_lessons DROP CONSTRAINT IF EXISTS course_lessons_content_type_check;
ALTER TABLE course_lessons ADD CONSTRAINT course_lessons_content_type_check
    CHECK (content_type IN ('text', 'video', 'document', 'link', 'assignment'));

-- Assignment submissions: history rows (resubmit after reject = new row;
-- the latest row per student+lesson is the current state).
CREATE TABLE IF NOT EXISTS course_assignment_submissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    lesson_id UUID NOT NULL REFERENCES course_lessons(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    file_url TEXT NOT NULL,
    file_name TEXT NOT NULL,
    file_size BIGINT,
    mime_type TEXT,
    note TEXT,
    status TEXT NOT NULL DEFAULT 'submitted' CHECK (status IN ('submitted', 'approved', 'rejected')),
    review_note TEXT,
    reviewed_by UUID REFERENCES users(id),
    reviewed_at TIMESTAMPTZ,
    submitted_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_cas_lesson_student
    ON course_assignment_submissions(tenant_id, lesson_id, student_id, submitted_at DESC);
CREATE INDEX IF NOT EXISTS idx_cas_status
    ON course_assignment_submissions(tenant_id, status, submitted_at DESC);
-- One pending submission per student+lesson, enforced by the DB.
CREATE UNIQUE INDEX IF NOT EXISTS idx_cas_one_pending
    ON course_assignment_submissions(tenant_id, lesson_id, student_id)
    WHERE status = 'submitted';
