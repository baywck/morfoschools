package blueprints

import (
	"context"
	"database/sql"
	"errors"

	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
)

// ADR-0017: exam-side kisi-kisi rows live directly on exam_questions (one row =
// one numbered item, sort_order = the number). The exam_blueprints header keeps
// title/status(locked)/lineage/totals. "slotID" parameters below are
// exam_questions ids — kept for caller compatibility.

func EnsureExamBlueprint(ctx context.Context, tx DBTX, tenantID, examID string) (string, error) {
	var title string
	_ = tx.QueryRowContext(ctx,
		`SELECT title FROM exams WHERE id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&title)
	return EnsureExamBlueprintWithTitle(ctx, tx, tenantID, examID, title)
}

func EnsureExamBlueprintWithTitle(ctx context.Context, tx DBTX, tenantID, examID, title string) (string, error) {
	var blueprintID string
	err := tx.QueryRowContext(ctx,
		`SELECT id::text FROM exam_blueprints WHERE exam_id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&blueprintID)
	if err == nil {
		return blueprintID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}

	// Creating a blueprint is an authoring act: refuse on non-draft exams so a
	// published/archived exam can't grow a fresh 'draft' blueprint that then
	// slips past every locked-status gate.
	var examStatus string
	if err := tx.QueryRowContext(ctx,
		`SELECT status FROM exams WHERE id = $1`, examID,
	).Scan(&examStatus); err != nil {
		return "", err
	}
	if examStatus != "draft" {
		return "", errors.New("exam is not in draft; blueprint cannot be created")
	}

	var curriculumID string
	if err := tx.QueryRowContext(ctx,
		`SELECT id::text FROM curricula WHERE code = 'merdeka' LIMIT 1`,
	).Scan(&curriculumID); err != nil {
		return "", err
	}

	if title == "" {
		title = "Kisi-Kisi"
	}

	if err := tx.QueryRowContext(ctx, `
		INSERT INTO exam_blueprints (
		    tenant_id, exam_id, source_template_id, source_template_version,
		    created_via, title, description, curriculum_id,
		    blueprint_type, total_slots, total_points, strict_coverage, status
		) VALUES ($1, $2, NULL, NULL, 'manual', $3, NULL, $4,
		          'reguler', 0, 0, false, 'draft')
		RETURNING id::text`,
		tenantID, examID, title, curriculumID,
	).Scan(&blueprintID); err != nil {
		return "", err
	}
	return blueprintID, nil
}

// blueprintExamContext resolves the owning exam + tenant + default section for
// a blueprint header, needed to insert spec-only question rows.
type blueprintExamContext struct {
	TenantID  string
	ExamID    string
	SectionID string
}

// ErrExamHasNoSections: exam_questions.section_id is NOT NULL, so a spec-only
// item cannot be appended to an exam whose sections were all deleted.
var ErrExamHasNoSections = errors.New("exam has no sections")

func resolveBlueprintExamContext(ctx context.Context, db Queryer, blueprintID string) (blueprintExamContext, error) {
	var out blueprintExamContext
	var sectionID sql.NullString
	err := db.QueryRowContext(ctx, `
		SELECT b.tenant_id::text, b.exam_id::text,
		       (SELECT sec.id::text FROM exam_sections sec
		         WHERE sec.exam_id = b.exam_id ORDER BY sec.sort_order LIMIT 1)
		  FROM exam_blueprints b WHERE b.id = $1`, blueprintID,
	).Scan(&out.TenantID, &out.ExamID, &sectionID)
	if err != nil {
		return out, err
	}
	if !sectionID.Valid || sectionID.String == "" {
		return out, ErrExamHasNoSections
	}
	out.SectionID = sectionID.String
	return out, nil
}

// AppendExamBlueprintSlot appends a spec-only exam item (content = ”) after
// the exam's last item and returns the new question id.
func AppendExamBlueprintSlot(ctx context.Context, tx DBTX, blueprintID string, p blueprintsdomain.SlotPayload) (string, error) {
	ec, err := resolveBlueprintExamContext(ctx, tx, blueprintID)
	if err != nil {
		return "", err
	}
	var nextPos int
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(sort_order), -1) + 1 FROM exam_questions WHERE exam_id = $1`,
		ec.ExamID,
	).Scan(&nextPos); err != nil {
		return "", err
	}
	q, args := blueprintsdomain.BuildQuestionSpecInsertSQL(ec.TenantID, ec.ExamID, ec.SectionID, nextPos, p)
	var id string
	if err := tx.QueryRowContext(ctx, q, args...).Scan(&id); err != nil {
		return "", err
	}
	if err := RecomputeExamBlueprintTotals(ctx, tx, blueprintID); err != nil {
		return "", err
	}
	return id, nil
}

// RecomputeExamBlueprintTotals refreshes the header's totals from the exam's
// question rows (every row counts as one kisi-kisi item).
func RecomputeExamBlueprintTotals(ctx context.Context, tx Execer, blueprintID string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE exam_blueprints b SET
		    total_slots  = (SELECT COUNT(*) FROM exam_questions q WHERE q.exam_id = b.exam_id),
		    total_points = (SELECT COALESCE(SUM(q.points), 0) FROM exam_questions q WHERE q.exam_id = b.exam_id),
		    updated_at = now()
		 WHERE b.id = $1`, blueprintID,
	)
	return err
}

// IsTemplateSlotLocked reports whether the exam item originates from a cloned
// template blueprint (question type locked in the UI). Post-merge there is no
// per-row template marker, so "template origin" = the blueprint was cloned from
// a template AND the row carries kisi-kisi spec (clone writes spec on every
// seeded row; plain manually-added questions have no spec and stay unlocked).
// ponytail: heuristic — a manual question that later gets spec filled in also
// locks; add a created_via column if that ever matters.
func IsTemplateSlotLocked(ctx context.Context, db Queryer, tenantID, questionID string) (bool, error) {
	var locked bool
	err := db.QueryRowContext(ctx, `
		SELECT b.source_template_id IS NOT NULL AND `+HasKisiSpec+`
		  FROM exam_questions q
		  JOIN exam_blueprints b ON b.exam_id = q.exam_id
		 WHERE q.id = $1 AND q.tenant_id = $2`,
		questionID, tenantID,
	).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return locked, nil
}

// LoadQuestionSpecPayload reads the kisi-kisi spec off an exam item row so the
// caller can merge a patch and re-validate. Mirrors LoadSlotPayload but reads
// sort_order (there is no `position` column on exam_questions).
func LoadQuestionSpecPayload(ctx context.Context, db Queryer, questionID string) (blueprintsdomain.SlotPayload, error) {
	var p blueprintsdomain.SlotPayload
	var sortOrder sql.NullInt64
	var competencyID, competencyCode, competencyDescription, materi, indikator sql.NullString
	var cognitiveLevel, difficulty, questionType, stimulusID, cpElementID sql.NullString
	var capaian, elemen, tp, materiPokok, kelas, semester, indikatorSoal sql.NullString
	var points sql.NullFloat64
	err := db.QueryRowContext(ctx, `SELECT sort_order, competency_id::text, competency_code, competency_description, materi, indikator,
		cognitive_level, difficulty, question_type, points, stimulus_id::text, cp_element_id::text,
		capaian_pembelajaran, elemen_cp, tujuan_pembelajaran, materi_pokok, kelas, semester, indikator_soal
		FROM exam_questions WHERE id=$1`, questionID).Scan(
		&sortOrder, &competencyID, &competencyCode, &competencyDescription, &materi, &indikator,
		&cognitiveLevel, &difficulty, &questionType, &points, &stimulusID, &cpElementID,
		&capaian, &elemen, &tp, &materiPokok, &kelas, &semester, &indikatorSoal,
	)
	if err != nil {
		return p, err
	}
	if sortOrder.Valid {
		v := int(sortOrder.Int64)
		p.Position = &v
	}
	p.CompetencyID = nullableStringPtr(competencyID)
	p.CompetencyCode = nullableStringPtr(competencyCode)
	p.CompetencyDescription = nullableStringPtr(competencyDescription)
	p.Materi = nullableStringPtr(materi)
	p.Indikator = nullableStringPtr(indikator)
	p.CognitiveLevel = nullableStringPtr(cognitiveLevel)
	p.Difficulty = nullableStringPtr(difficulty)
	p.QuestionType = nullableStringPtr(questionType)
	p.Points = nullableFloatPtr(points)
	p.StimulusID = nullableStringPtr(stimulusID)
	p.CPElementID = nullableStringPtr(cpElementID)
	p.CapaianPembelajaran = nullableStringPtr(capaian)
	p.ElemenCP = nullableStringPtr(elemen)
	p.TujuanPembelajaran = nullableStringPtr(tp)
	p.MateriPokok = nullableStringPtr(materiPokok)
	p.Kelas = nullableStringPtr(kelas)
	p.Semester = nullableStringPtr(semester)
	p.IndikatorSoal = nullableStringPtr(indikatorSoal)
	return p, nil
}

// UpdateExamBlueprintSlot updates the spec side of an exam item row.
func UpdateExamBlueprintSlot(ctx context.Context, tx Execer, tenantID, questionID string, p blueprintsdomain.SlotPayload) (bool, error) {
	q, args := blueprintsdomain.BuildQuestionSpecUpdateSQL(questionID, tenantID, p)
	if q == "" {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, q, args...); err != nil {
		return false, err
	}
	return true, nil
}

// NextSlotPosition remains for the TEMPLATE slots table (position column).
func NextSlotPosition(ctx context.Context, db Queryer, table, parentCol, parentID string) int {
	var pos int
	_ = db.QueryRowContext(ctx,
		"SELECT COALESCE(MAX(position), -1) + 1 FROM "+table+" WHERE "+parentCol+" = $1",
		parentID,
	).Scan(&pos)
	return pos
}

// RecomputeBlueprintTotals remains for the TEMPLATE side (generic tables).
func RecomputeBlueprintTotals(ctx context.Context, db Execer, parentTable, slotsTable, parentCol, parentID string) error {
	_, err := db.ExecContext(ctx, `
		UPDATE `+parentTable+` SET
		    total_slots = (SELECT COUNT(*) FROM `+slotsTable+` WHERE `+parentCol+` = $1),
		    total_points = (SELECT COALESCE(SUM(points), 0) FROM `+slotsTable+` WHERE `+parentCol+` = $1),
		    updated_at = now()
		 WHERE id = $1`, parentID)
	return err
}

type ExamBlueprintRef struct {
	BlueprintID string
	Status      string
}

// ResolveExamBlueprint reports the blueprint id + EFFECTIVE status: a
// non-draft exam (published OR archived) always resolves as 'locked', even if
// the stored blueprint status is still 'draft' (an exam archived straight from
// draft never went through publish's lock). Every mutation gate keys off this
// one resolver, so the freeze applies uniformly.
func ResolveExamBlueprint(ctx context.Context, db Queryer, examID string) (ExamBlueprintRef, error) {
	var ref ExamBlueprintRef
	err := db.QueryRowContext(ctx, `
		SELECT b.id::text, CASE WHEN e.status <> 'draft' THEN 'locked' ELSE b.status END
		  FROM exam_blueprints b
		  JOIN exams e ON e.id = b.exam_id
		 WHERE b.exam_id = $1`, examID,
	).Scan(&ref.BlueprintID, &ref.Status)
	return ref, err
}

// DeleteExamBlueprintSlot deletes the exam item row entirely (spec + content —
// one entity; options cascade via FK). Tenant-scoped in SQL as defense in depth,
// matching every other exam_questions mutation.
func DeleteExamBlueprintSlot(ctx context.Context, db Execer, tenantID, questionID string) error {
	_, err := db.ExecContext(ctx,
		`DELETE FROM exam_questions WHERE id = $1 AND tenant_id = $2`, questionID, tenantID)
	return err
}

type ExamSlotParent struct {
	ExamID          string
	BlueprintID     string
	BlueprintStatus string
	TenantID        string
}

func ResolveExamSlotParent(ctx context.Context, db Queryer, questionID string) (ExamSlotParent, error) {
	var parent ExamSlotParent
	// Effective status: non-draft exam == locked (see ResolveExamBlueprint).
	err := db.QueryRowContext(ctx, `
		SELECT q.exam_id::text, b.id::text,
		       CASE WHEN e.status <> 'draft' THEN 'locked' ELSE b.status END,
		       q.tenant_id::text
		  FROM exam_questions q
		  JOIN exam_blueprints b ON b.exam_id = q.exam_id
		  JOIN exams e ON e.id = q.exam_id
		 WHERE q.id = $1`, questionID,
	).Scan(&parent.ExamID, &parent.BlueprintID, &parent.BlueprintStatus, &parent.TenantID)
	return parent, err
}

func UpdateBlueprintSlotAndTotals(ctx context.Context, tx DBTX, tenantID, questionID, blueprintID string, p blueprintsdomain.SlotPayload) (bool, error) {
	updated, err := UpdateExamBlueprintSlot(ctx, tx, tenantID, questionID, p)
	if err != nil || !updated {
		return updated, err
	}
	if err := RecomputeExamBlueprintTotals(ctx, tx, blueprintID); err != nil {
		return false, err
	}
	return true, nil
}
