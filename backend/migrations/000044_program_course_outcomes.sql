-- 000044_program_course_outcomes.sql
-- Programs orchestrate order/requiredness; Courses and Exams own outcomes.

-- Durable, terminal Course completion. Existence means the student has
-- completed the frozen published Course definition.
CREATE TABLE IF NOT EXISTS course_completions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    completed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(tenant_id, student_id, course_id)
);
CREATE INDEX IF NOT EXISTS idx_course_completions_course
    ON course_completions(tenant_id, course_id, completed_at);

-- Backfill terminal outcomes for students who completed every lesson before
-- the canonical outcome table existed.
INSERT INTO course_completions (tenant_id, student_id, course_id, completed_at)
SELECT cp.tenant_id, cp.student_id, cp.course_id, MAX(cp.completed_at)
FROM course_progress cp
WHERE cp.completed
  AND EXISTS (SELECT 1 FROM course_lessons l JOIN course_modules m ON m.id=l.module_id WHERE m.course_id=cp.course_id)
  AND NOT EXISTS (
    SELECT 1 FROM course_lessons l JOIN course_modules m ON m.id=l.module_id
    WHERE m.course_id=cp.course_id
      AND NOT EXISTS (
        SELECT 1 FROM course_progress done
        WHERE done.tenant_id=cp.tenant_id AND done.student_id=cp.student_id
          AND done.lesson_id=l.id AND done.completed
      )
  )
GROUP BY cp.tenant_id, cp.student_id, cp.course_id
ON CONFLICT (tenant_id, student_id, course_id) DO NOTHING;

-- Preserve canonical evidence behind Program projections.
ALTER TABLE program_item_progress
    ADD COLUMN IF NOT EXISTS course_completion_id UUID REFERENCES course_completions(id),
    ADD COLUMN IF NOT EXISTS exam_attempt_id UUID REFERENCES exam_attempts(id);

-- Ambiguous/unused Program policy fields. Existing production audit was
-- empty/default before this migration; source domains own these decisions.
ALTER TABLE program_sections DROP COLUMN IF EXISTS is_required;
ALTER TABLE program_items
    DROP COLUMN IF EXISTS passing_grade,
    DROP COLUMN IF EXISTS max_attempts,
    DROP COLUMN IF EXISTS due_at,
    DROP COLUMN IF EXISTS config;
DROP TABLE IF EXISTS program_exam_attempts;

-- A Program item is composition, not grading policy. The Course/Exam item
-- itself remains the referenced source; one occurrence per Program.
CREATE UNIQUE INDEX IF NOT EXISTS idx_program_items_unique_source
    ON program_items(tenant_id, program_id, item_type, item_id);
