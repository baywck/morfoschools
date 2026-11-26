-- 000041_merge_slots_into_questions.sql
-- ADR-0017: merge exam-side kisi-kisi slots INTO exam_questions.
-- One row = one numbered exam item: kisi-kisi spec + question content.
-- sort_order is the single item number (0-based; displayed 1-based).
-- Rows may be spec-only (content = '') or content-only (spec columns NULL)
-- while the exam is a draft; publish gates on computed completeness.
--
-- blueprint_templates / blueprint_template_slots (library) and the
-- exam_blueprints header (title/status-locked/lineage/totals) are unchanged.
-- akm_* columns are intentionally NOT carried over (no code references).

-- 1) Spec columns move onto exam_questions (all nullable — content-only rows
--    and non-kisi-kisi exams simply leave them NULL).
ALTER TABLE exam_questions
    ADD COLUMN IF NOT EXISTS cp_element_id UUID REFERENCES curriculum_cp_elements(id),
    ADD COLUMN IF NOT EXISTS capaian_pembelajaran TEXT,
    ADD COLUMN IF NOT EXISTS elemen_cp TEXT,
    ADD COLUMN IF NOT EXISTS tujuan_pembelajaran TEXT,
    ADD COLUMN IF NOT EXISTS materi_pokok TEXT,
    ADD COLUMN IF NOT EXISTS kelas TEXT,
    ADD COLUMN IF NOT EXISTS semester TEXT,
    ADD COLUMN IF NOT EXISTS indikator_soal TEXT,
    ADD COLUMN IF NOT EXISTS cognitive_level TEXT
        CHECK (cognitive_level IS NULL OR cognitive_level IN ('C1','C2','C3','C4','C5','C6')),
    ADD COLUMN IF NOT EXISTS difficulty TEXT
        CHECK (difficulty IS NULL OR difficulty IN ('mudah','sedang','sulit')),
    ADD COLUMN IF NOT EXISTS materi TEXT,
    ADD COLUMN IF NOT EXISTS indikator TEXT,
    ADD COLUMN IF NOT EXISTS competency_id UUID REFERENCES competencies(id),
    ADD COLUMN IF NOT EXISTS competency_code TEXT,
    ADD COLUMN IF NOT EXISTS competency_description TEXT;

-- 2) Defensive data merge (DB is expected to be empty of legacy rows, but the
--    migration must be correct regardless).
DO $$
BEGIN
    IF to_regclass('exam_blueprint_slots') IS NOT NULL THEN
        -- 2a) Questions already linked to a slot: copy the slot's spec onto the row.
        UPDATE exam_questions q
           SET cp_element_id          = s.cp_element_id,
               capaian_pembelajaran   = s.capaian_pembelajaran,
               elemen_cp              = s.elemen_cp,
               tujuan_pembelajaran    = s.tujuan_pembelajaran,
               materi_pokok           = s.materi_pokok,
               kelas                  = s.kelas,
               semester               = s.semester,
               indikator_soal         = s.indikator_soal,
               cognitive_level        = s.cognitive_level,
               difficulty             = s.difficulty,
               materi                 = s.materi,
               indikator              = s.indikator,
               competency_id          = s.competency_id,
               competency_code        = s.competency_code,
               competency_description = s.competency_description,
               sort_order             = s.position
          FROM exam_blueprint_slots s
         WHERE q.blueprint_slot_id = s.id;

        -- 2b) Slots with no linked question become spec-only rows (content = '',
        --     the existing drafting convention; question_type falls back to
        --     multiple_choice; section = the exam's first section).
        INSERT INTO exam_questions (
            tenant_id, exam_id, section_id, question_type, content, points, sort_order,
            cp_element_id, capaian_pembelajaran, elemen_cp, tujuan_pembelajaran,
            materi_pokok, kelas, semester, indikator_soal, cognitive_level, difficulty,
            materi, indikator, competency_id, competency_code, competency_description
        )
        SELECT b.tenant_id, b.exam_id,
               (SELECT sec.id FROM exam_sections sec
                 WHERE sec.exam_id = b.exam_id ORDER BY sec.sort_order LIMIT 1),
               COALESCE(s.question_type, 'multiple_choice'), '', s.points, s.position,
               s.cp_element_id, s.capaian_pembelajaran, s.elemen_cp, s.tujuan_pembelajaran,
               s.materi_pokok, s.kelas, s.semester, s.indikator_soal, s.cognitive_level,
               s.difficulty, s.materi, s.indikator, s.competency_id, s.competency_code,
               s.competency_description
          FROM exam_blueprint_slots s
          JOIN exam_blueprints b ON b.id = s.exam_blueprint_id
         WHERE NOT EXISTS (
                   SELECT 1 FROM exam_questions q WHERE q.blueprint_slot_id = s.id);
    END IF;
END $$;

-- 3) Drop the collapsed relationship and the slots table.
DROP INDEX IF EXISTS idx_exam_questions_one_per_slot;
ALTER TABLE exam_questions DROP COLUMN IF EXISTS blueprint_slot_id;
DROP TABLE IF EXISTS exam_blueprint_slots;

-- 4) Helpful index for spec-bearing rows per exam (kisi-kisi tab ordering).
CREATE INDEX IF NOT EXISTS idx_exam_questions_exam_sort
    ON exam_questions(exam_id, sort_order, id);

-- NOTE (deliberate): no UNIQUE(exam_id, sort_order) yet — per-section position
-- helpers still assign mixed positions; ordering integrity stays in the service
-- layer until the drag-to-reorder feature lands (see ADR-0017).
