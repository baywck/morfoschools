-- 000047_course_grade_level.sql
-- Optional course grade metadata, mirroring 000025_exam_grade_level. Brings
-- courses in line with exams and programs, which both already carry it, and
-- gives the course agent the field it needs to derive a Kurikulum Merdeka
-- phase (kelas -> fase) for optional CP grounding.

ALTER TABLE courses
  ADD COLUMN IF NOT EXISTS grade_level TEXT;

CREATE INDEX IF NOT EXISTS idx_courses_tenant_grade_level
  ON courses(tenant_id, grade_level);
