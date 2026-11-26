-- 000043_program_ownership_assignments.sql
-- Teacher-owned programs, all-students assignments, and overlap-safe enrollment sources.

ALTER TABLE programs ADD COLUMN IF NOT EXISTS owner_user_id UUID REFERENCES users(id);
UPDATE programs SET owner_user_id = created_by WHERE owner_user_id IS NULL;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM programs WHERE owner_user_id IS NULL) THEN
        RAISE EXCEPTION 'programs.owner_user_id cannot be backfilled; repair programs with NULL created_by first';
    END IF;
END $$;
ALTER TABLE programs ALTER COLUMN owner_user_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_programs_tenant_owner_status
    ON programs(tenant_id, owner_user_id, status);

-- Add a tenant-wide assignment target. target_id is absent only for all_students.
ALTER TABLE program_assignments DROP CONSTRAINT IF EXISTS program_assignments_target_type_check;
ALTER TABLE program_assignments ALTER COLUMN target_id DROP NOT NULL;
ALTER TABLE program_assignments ADD CONSTRAINT program_assignments_target_type_check
    CHECK (target_type IN ('class_section', 'student', 'all_students'));
ALTER TABLE program_assignments ADD CONSTRAINT program_assignments_target_pair_check
    CHECK (
        (target_type = 'all_students' AND target_id IS NULL)
        OR (target_type IN ('class_section', 'student') AND target_id IS NOT NULL)
    );
CREATE UNIQUE INDEX IF NOT EXISTS idx_program_assignments_active_target
    ON program_assignments(tenant_id, program_id, target_type, target_id)
    WHERE status = 'active' AND target_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_program_assignments_active_all_students
    ON program_assignments(tenant_id, program_id)
    WHERE status = 'active' AND target_type = 'all_students';

-- One enrollment can be reached through several assignment sources
-- (direct + class + all students). This junction is the source of truth;
-- program_enrollments.assignment_id stays temporarily for compatibility.
CREATE TABLE IF NOT EXISTS program_enrollment_sources (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    enrollment_id UUID NOT NULL REFERENCES program_enrollments(id) ON DELETE CASCADE,
    assignment_id UUID NOT NULL REFERENCES program_assignments(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(enrollment_id, assignment_id)
);
CREATE INDEX IF NOT EXISTS idx_program_enrollment_sources_assignment
    ON program_enrollment_sources(tenant_id, assignment_id);

INSERT INTO program_enrollment_sources (tenant_id, enrollment_id, assignment_id)
SELECT tenant_id, id, assignment_id
FROM program_enrollments
WHERE assignment_id IS NOT NULL
ON CONFLICT (enrollment_id, assignment_id) DO NOTHING;
