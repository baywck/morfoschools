package blueprints

import (
	"context"
	"database/sql"
)

// ADR-0017: exam items are single exam_questions rows carrying both kisi-kisi
// spec and question content. This read model keeps the SlotWithQuestion JSON
// shape for the frontend: SlotRow holds the spec, and Question is populated when
// the row has authored content (content <> '').
//
// Item numbering contract: the teacher-facing "nomor" is the 1-based ordinal of
// the row in ItemOrderBy order — NOT sort_order+1. sort_order is only a sort key
// (section-scoped for manual creates, exam-wide for appends; see ADR-0017 note on
// the deferred UNIQUE constraint), so ordinals are the only stable address.

type StimulusRef struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type GroupRef struct {
	ID            string  `json:"id"`
	StimulusTitle *string `json:"stimulusTitle,omitempty"`
}

type SlotQuestion struct {
	ID           string       `json:"id"`
	Content      string       `json:"content"`
	QuestionType string       `json:"questionType"`
	Points       float64      `json:"points"`
	SortOrder    int          `json:"sortOrder"`
	Stimulus     *StimulusRef `json:"stimulus,omitempty"`
	Group        *GroupRef    `json:"group,omitempty"`
}

type SlotWithQuestion struct {
	SlotRow
	Question *SlotQuestion `json:"question"`
}

type SlotsWithQuestionsResult struct {
	Slots            []SlotWithQuestion `json:"slots"`
	Filled           int                `json:"-"`
	SourceTemplateID *string            `json:"sourceTemplateId,omitempty"`
}

func ListSlotsWithQuestions(ctx context.Context, db DB, examID, tenantID string) (SlotsWithQuestionsResult, error) {
	var result SlotsWithQuestionsResult
	var bpTemplateID sql.NullString
	_ = db.QueryRowContext(ctx,
		`SELECT source_template_id::text FROM exam_blueprints WHERE exam_id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&bpTemplateID)
	if bpTemplateID.Valid && bpTemplateID.String != "" {
		v := bpTemplateID.String
		result.SourceTemplateID = &v
	}

	rows, err := db.QueryContext(ctx, `
		SELECT q.id::text, q.sort_order, q.competency_id::text, q.competency_code,
		       q.competency_description, q.materi, q.indikator, q.cognitive_level,
		       q.difficulty, q.question_type, q.points, q.stimulus_id::text,
		       q.cp_element_id::text, q.capaian_pembelajaran, q.elemen_cp,
		       q.tujuan_pembelajaran, q.materi_pokok, q.kelas, q.semester, q.indikator_soal,
		       q.created_at::text, q.content, q.group_id::text,
		       st.title, g.stimulus_title_snapshot
		  FROM exam_questions q
		  LEFT JOIN stimuli st ON st.id = q.stimulus_id
		  LEFT JOIN exam_question_groups g ON g.id = q.group_id
		 WHERE q.exam_id = $1 AND q.tenant_id = $2
		 ORDER BY `+ItemOrderBy, examID, tenantID)
	if err != nil {
		return result, err
	}
	defer rows.Close()

	result.Slots = make([]SlotWithQuestion, 0)
	for rows.Next() {
		var s SlotWithQuestion
		var compID, stimID sql.NullString
		var content, groupID, stimulusTitle, groupSnapTitle sql.NullString
		if err := rows.Scan(&s.ID, &s.Position, &compID, &s.CompetencyCode, &s.CompetencyDescription,
			&s.Materi, &s.Indikator, &s.CognitiveLevel, &s.Difficulty, &s.QuestionType, &s.Points,
			&stimID, &s.CPElementID, &s.CapaianPembelajaran, &s.ElemenCP, &s.TujuanPembelajaran,
			&s.MateriPokok, &s.Kelas, &s.Semester, &s.IndikatorSoal, &s.CreatedAt,
			&content, &groupID, &stimulusTitle, &groupSnapTitle); err != nil {
			return result, err
		}
		if compID.Valid {
			v := compID.String
			s.CompetencyID = &v
		}
		if stimID.Valid {
			v := stimID.String
			s.StimulusID = &v
		}
		// A row with authored content is a "question"; empty content is a
		// spec-only draft item (rendered as an empty numbered card).
		if content.Valid && content.String != "" {
			s.QuestionID = &s.ID
			s.Filled = true
			result.Filled++
			sq := &SlotQuestion{ID: s.ID, Content: content.String, QuestionType: derefStr(s.QuestionType), Points: s.Points, SortOrder: s.Position}
			if stimID.Valid {
				ref := StimulusRef{ID: stimID.String}
				if stimulusTitle.Valid {
					ref.Title = stimulusTitle.String
				}
				sq.Stimulus = &ref
			}
			if groupID.Valid {
				ref := GroupRef{ID: groupID.String}
				if groupSnapTitle.Valid {
					t := groupSnapTitle.String
					ref.StimulusTitle = &t
				}
				sq.Group = &ref
			}
			s.Question = sq
		}
		result.Slots = append(result.Slots, s)
	}
	return result, rows.Err()
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
