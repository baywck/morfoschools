package blueprints

import (
	"context"
	"database/sql"

	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
)

type TemplateSlotParent struct {
	TemplateID string
	TenantID   string
}

func InsertSlot(ctx context.Context, db Queryer, table, parentCol, parentID string, position int, p blueprintsdomain.SlotPayload) (string, error) {
	q, args := blueprintsdomain.BuildSlotInsertSQL(table, parentCol, parentID, position, p)
	var id string
	err := db.QueryRowContext(ctx, q, args...).Scan(&id)
	return id, err
}

func ResolveTemplateSlotParent(ctx context.Context, db Queryer, slotID string) (TemplateSlotParent, error) {
	var parent TemplateSlotParent
	err := db.QueryRowContext(ctx, `
		SELECT t.id::text, t.tenant_id::text
		  FROM blueprint_template_slots s
		  JOIN blueprint_templates t ON t.id = s.template_id
		 WHERE s.id = $1`, slotID,
	).Scan(&parent.TemplateID, &parent.TenantID)
	return parent, err
}

func UpdateSlot(ctx context.Context, db Execer, table, slotID string, p blueprintsdomain.SlotPayload) (bool, error) {
	q, args := blueprintsdomain.BuildSlotUpdateSQL(table, slotID, p)
	if q == "" {
		return false, nil
	}
	_, err := db.ExecContext(ctx, q, args...)
	return err == nil, err
}

func DeleteTemplateSlot(ctx context.Context, db Execer, slotID string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM blueprint_template_slots WHERE id = $1`, slotID)
	return err
}

func nullableStringPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	v := ns.String
	return &v
}

func nullableFloatPtr(nf sql.NullFloat64) *float64 {
	if !nf.Valid {
		return nil
	}
	v := nf.Float64
	return &v
}

func LoadSlotPayload(ctx context.Context, db Queryer, table, slotID string) (blueprintsdomain.SlotPayload, error) {
	var p blueprintsdomain.SlotPayload
	var position sql.NullInt64
	var competencyID, competencyCode, competencyDescription, materi, indikator sql.NullString
	var cognitiveLevel, difficulty, questionType, stimulusID, cpElementID sql.NullString
	var capaian, elemen, tp, materiPokok, kelas, semester, indikatorSoal sql.NullString
	var points sql.NullFloat64
	err := db.QueryRowContext(ctx, `SELECT position, competency_id::text, competency_code, competency_description, materi, indikator,
		cognitive_level, difficulty, question_type, points, stimulus_id::text, cp_element_id::text,
		capaian_pembelajaran, elemen_cp, tujuan_pembelajaran, materi_pokok, kelas, semester, indikator_soal
		FROM `+table+` WHERE id=$1`, slotID).Scan(
		&position, &competencyID, &competencyCode, &competencyDescription, &materi, &indikator,
		&cognitiveLevel, &difficulty, &questionType, &points, &stimulusID, &cpElementID,
		&capaian, &elemen, &tp, &materiPokok, &kelas, &semester, &indikatorSoal,
	)
	if err != nil {
		return p, err
	}
	if position.Valid {
		v := int(position.Int64)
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
