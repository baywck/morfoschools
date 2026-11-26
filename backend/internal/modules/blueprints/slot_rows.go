package blueprints

import (
	"context"
	"database/sql"
)

type SlotRow struct {
	ID                    string  `json:"id"`
	Position              int     `json:"position"`
	CompetencyID          *string `json:"competencyId,omitempty"`
	CompetencyCode        *string `json:"competencyCode,omitempty"`
	CompetencyDescription *string `json:"competencyDescription,omitempty"`
	Materi                *string `json:"materi,omitempty"`
	Indikator             *string `json:"indikator,omitempty"`
	CognitiveLevel        *string `json:"cognitiveLevel,omitempty"`
	Difficulty            *string `json:"difficulty,omitempty"`
	QuestionType          *string `json:"questionType,omitempty"`
	Points                float64 `json:"points"`
	StimulusID            *string `json:"stimulusId,omitempty"`
	CPElementID           *string `json:"cpElementId,omitempty"`
	CapaianPembelajaran   *string `json:"capaianPembelajaran,omitempty"`
	ElemenCP              *string `json:"elemenCp,omitempty"`
	TujuanPembelajaran    *string `json:"tujuanPembelajaran,omitempty"`
	MateriPokok           *string `json:"materiPokok,omitempty"`
	Kelas                 *string `json:"kelas,omitempty"`
	Semester              *string `json:"semester,omitempty"`
	IndikatorSoal         *string `json:"indikatorSoal,omitempty"`
	QuestionID            *string `json:"questionId,omitempty"`
	Filled                bool    `json:"filled"`
	CreatedAt             string  `json:"createdAt"`
}

// ListExamBlueprintSlots lists an exam's items (exam_questions rows) in the
// SlotRow shape. ADR-0017: spec columns live on the row; a row with authored
// content is "filled".
func ListExamBlueprintSlots(ctx context.Context, db Querier, examID string) ([]SlotRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT q.id::text, q.sort_order, q.competency_id::text, q.competency_code,
		       q.competency_description, q.materi, q.indikator, q.cognitive_level,
		       q.difficulty, q.question_type, q.points, q.stimulus_id::text,
		       q.cp_element_id::text, q.capaian_pembelajaran, q.elemen_cp,
		       q.tujuan_pembelajaran, q.materi_pokok, q.kelas, q.semester, q.indikator_soal,
		       q.created_at::text, q.content
		  FROM exam_questions q
		 WHERE q.exam_id = $1
		 ORDER BY `+ItemOrderBy, examID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SlotRow, 0)
	for rows.Next() {
		var s SlotRow
		var compID, stimID, content sql.NullString
		if err := rows.Scan(&s.ID, &s.Position,
			&compID, &s.CompetencyCode,
			&s.CompetencyDescription, &s.Materi, &s.Indikator,
			&s.CognitiveLevel, &s.Difficulty, &s.QuestionType,
			&s.Points, &stimID,
			&s.CPElementID, &s.CapaianPembelajaran, &s.ElemenCP,
			&s.TujuanPembelajaran, &s.MateriPokok, &s.Kelas, &s.Semester, &s.IndikatorSoal,
			&s.CreatedAt, &content); err != nil {
			return nil, err
		}
		if compID.Valid {
			v := compID.String
			s.CompetencyID = &v
		}
		if stimID.Valid {
			v := stimID.String
			s.StimulusID = &v
		}
		if content.Valid && content.String != "" {
			id := s.ID
			s.QuestionID = &id
			s.Filled = true
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func ListTemplateSlots(ctx context.Context, db Querier, templateID string) ([]SlotRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id::text, position, competency_id::text, competency_code,
		       competency_description, materi, indikator, cognitive_level,
		       difficulty, question_type, points, stimulus_id::text,
		       cp_element_id::text, capaian_pembelajaran, elemen_cp,
		       tujuan_pembelajaran, materi_pokok, kelas, semester, indikator_soal,
		       created_at::text
		  FROM blueprint_template_slots
		 WHERE template_id = $1
		 ORDER BY position`, templateID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SlotRow, 0)
	for rows.Next() {
		var s SlotRow
		var compID, stimID sql.NullString
		if err := rows.Scan(&s.ID, &s.Position,
			&compID, &s.CompetencyCode,
			&s.CompetencyDescription, &s.Materi, &s.Indikator,
			&s.CognitiveLevel, &s.Difficulty, &s.QuestionType,
			&s.Points, &stimID,
			&s.CPElementID, &s.CapaianPembelajaran, &s.ElemenCP,
			&s.TujuanPembelajaran, &s.MateriPokok, &s.Kelas, &s.Semester, &s.IndikatorSoal,
			&s.CreatedAt); err != nil {
			return nil, err
		}
		if compID.Valid {
			v := compID.String
			s.CompetencyID = &v
		}
		if stimID.Valid {
			v := stimID.String
			s.StimulusID = &v
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
