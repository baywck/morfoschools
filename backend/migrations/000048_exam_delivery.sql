-- 000048_exam_delivery.sql
-- Exam delivery: proctoring policy, attempt runtime state, and proctor duty.
-- The attempt/response/integrity tables have existed since 000006 but were
-- never written to; this migration adds only what taking an exam needs.

-- Delivery policy on the exam. Explicit columns rather than a JSONB blob,
-- matching shuffle_questions/show_result_immediately already on this table.
-- max_violations = 0 means "warn and record, never freeze".
ALTER TABLE exams
    ADD COLUMN IF NOT EXISTS max_attempts       INTEGER NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS proctoring_enabled BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS require_fullscreen BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS block_tab_switch   BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS block_copy_paste   BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS max_violations     INTEGER NOT NULL DEFAULT 3;

ALTER TABLE exams DROP CONSTRAINT IF EXISTS exams_max_attempts_check;
ALTER TABLE exams ADD CONSTRAINT exams_max_attempts_check CHECK (max_attempts >= 1);
ALTER TABLE exams DROP CONSTRAINT IF EXISTS exams_max_violations_check;
ALTER TABLE exams ADD CONSTRAINT exams_max_violations_check CHECK (max_violations >= 0);

-- Attempt runtime state.
--   paper            frozen copy of what this student sees, built once at start.
--                    Published exams remain editable, so without this a teacher
--                    edit mid-session would change the paper under the student.
--                    It also turns every resume into a single-row read.
--   deadline_at      server-authoritative clock. NULL when the exam is untimed.
--   frozen_at        set when violations hit the limit; a frozen attempt is
--                    still 'in_progress', so the status CHECK stays untouched
--                    and "is this attempt live" remains one predicate.
--   unlock_statement the student's written explanation, read by the proctor.
ALTER TABLE exam_attempts
    ADD COLUMN IF NOT EXISTS attempt_no       INTEGER NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS paper            JSONB,
    ADD COLUMN IF NOT EXISTS deadline_at      TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS violation_count  INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS frozen_at        TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS unlock_statement TEXT,
    ADD COLUMN IF NOT EXISTS auto_submitted   BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS last_seen_at     TIMESTAMPTZ;

-- One live attempt per student per exam, and attempt numbering that cannot
-- race: both are enforced by the database, not by application checks.
CREATE UNIQUE INDEX IF NOT EXISTS idx_exam_attempts_one_active
    ON exam_attempts(tenant_id, exam_id, student_id)
    WHERE status = 'in_progress';
CREATE UNIQUE INDEX IF NOT EXISTS idx_exam_attempts_no
    ON exam_attempts(tenant_id, exam_id, student_id, attempt_no);
-- Proctor monitoring reads live attempts of one exam, frozen ones first.
CREATE INDEX IF NOT EXISTS idx_exam_attempts_monitor
    ON exam_attempts(tenant_id, exam_id, status, frozen_at);

-- exam_questions.correct_count may exceed 1 (multi-answer multiple choice),
-- so a single selected_option_id cannot hold the answer. The legacy column
-- stays for old data; delivery code reads and writes only the array.
ALTER TABLE exam_responses
    ADD COLUMN IF NOT EXISTS selected_option_ids UUID[],
    ADD COLUMN IF NOT EXISTS flagged BOOLEAN NOT NULL DEFAULT false;

-- Proctor duty. The teacher watching a room is often not the subject teacher,
-- so exam write access is the wrong permission for unlocking — this is its
-- own assignment. class_section_id NULL means "every class taking this exam".
CREATE TABLE IF NOT EXISTS exam_proctors (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    exam_id UUID NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
    class_section_id UUID REFERENCES class_sections(id) ON DELETE CASCADE,
    teacher_id UUID NOT NULL REFERENCES teachers(id) ON DELETE CASCADE,
    assigned_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Two partial indexes because NULL is never equal to NULL in a unique index.
CREATE UNIQUE INDEX IF NOT EXISTS idx_exam_proctors_class
    ON exam_proctors(exam_id, teacher_id, class_section_id)
    WHERE class_section_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_exam_proctors_all_classes
    ON exam_proctors(exam_id, teacher_id)
    WHERE class_section_id IS NULL;
CREATE INDEX IF NOT EXISTS idx_exam_proctors_exam ON exam_proctors(tenant_id, exam_id);
CREATE INDEX IF NOT EXISTS idx_exam_proctors_teacher ON exam_proctors(teacher_id, exam_id);
