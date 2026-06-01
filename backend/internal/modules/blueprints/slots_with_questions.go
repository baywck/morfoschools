package blueprints

import (
	"context"
	"database/sql"
)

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

type UnlinkedQuestionRow struct {
	ID           string       `json:"id"`
	Content      string       `json:"content"`
	QuestionType string       `json:"questionType"`
	Points       float64      `json:"points"`
	SortOrder    int          `json:"sortOrder"`
	Stimulus     *StimulusRef `json:"stimulus,omitempty"`
	Group        *GroupRef    `json:"group,omitempty"`
}

type SlotsWithQuestionsResult struct {
	Slots            []SlotWithQuestion    `json:"slots"`
	Unlinked         []UnlinkedQuestionRow `json:"unlinked"`
	Filled           int                   `json:"-"`
	SourceTemplateID *string               `json:"sourceTemplateId,omitempty"`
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
		SELECT s.id::text, s.position, s.competency_id::text, s.competency_code,
		       s.competency_description, s.materi, s.indikator, s.cognitive_level,
		       s.difficulty, s.question_type, s.points, s.stimulus_id::text,
		       s.cp_element_id::text, s.capaian_pembelajaran, s.elemen_cp,
		       s.tujuan_pembelajaran, s.materi_pokok, s.kelas, s.semester, s.indikator_soal,
		       s.created_at::text,
		       q.id::text, q.content, q.question_type, q.points, q.sort_order,
		       q.stimulus_id::text, q.group_id::text,
		       st.title, g.stimulus_title_snapshot
		  FROM exam_blueprint_slots s
		  JOIN exam_blueprints b ON b.id = s.exam_blueprint_id
		  LEFT JOIN exam_questions q ON q.blueprint_slot_id = s.id
		  LEFT JOIN stimuli st ON st.id = q.stimulus_id
		  LEFT JOIN exam_question_groups g ON g.id = q.group_id
		 WHERE b.exam_id = $1 AND b.tenant_id = $2
		 ORDER BY s.position`, examID, tenantID)
	if err != nil {
		return result, err
	}
	defer rows.Close()

	result.Slots = make([]SlotWithQuestion, 0)
	for rows.Next() {
		var s SlotWithQuestion
		var compID, stimID sql.NullString
		var qID, qContent, qType sql.NullString
		var qPoints sql.NullFloat64
		var qSortOrder sql.NullInt64
		var qStimulusID, qGroupID, qStimulusTitle, qGroupSnapTitle sql.NullString
		if err := rows.Scan(&s.ID, &s.Position, &compID, &s.CompetencyCode, &s.CompetencyDescription, &s.Materi, &s.Indikator, &s.CognitiveLevel, &s.Difficulty, &s.QuestionType, &s.Points, &stimID, &s.CPElementID, &s.CapaianPembelajaran, &s.ElemenCP, &s.TujuanPembelajaran, &s.MateriPokok, &s.Kelas, &s.Semester, &s.IndikatorSoal, &s.CreatedAt, &qID, &qContent, &qType, &qPoints, &qSortOrder, &qStimulusID, &qGroupID, &qStimulusTitle, &qGroupSnapTitle); err != nil {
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
		if qID.Valid {
			s.QuestionID = &qID.String
			s.Filled = true
			result.Filled++
			s.Question = &SlotQuestion{ID: qID.String, Content: qContent.String}
			if qType.Valid {
				s.Question.QuestionType = qType.String
			}
			if qPoints.Valid {
				s.Question.Points = qPoints.Float64
			}
			if qSortOrder.Valid {
				s.Question.SortOrder = int(qSortOrder.Int64)
			}
			if qStimulusID.Valid {
				ref := StimulusRef{ID: qStimulusID.String}
				if qStimulusTitle.Valid {
					ref.Title = qStimulusTitle.String
				}
				s.Question.Stimulus = &ref
			}
			if qGroupID.Valid {
				ref := GroupRef{ID: qGroupID.String}
				if qGroupSnapTitle.Valid {
					t := qGroupSnapTitle.String
					ref.StimulusTitle = &t
				}
				s.Question.Group = &ref
			}
		}
		result.Slots = append(result.Slots, s)
	}
	if err := rows.Err(); err != nil {
		return result, err
	}

	result.Unlinked, err = listUnlinkedQuestions(ctx, db, examID, tenantID)
	return result, err
}

func listUnlinkedQuestions(ctx context.Context, db Querier, examID, tenantID string) ([]UnlinkedQuestionRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT q.id::text, q.content, q.question_type, q.points, q.sort_order,
		       q.stimulus_id::text, q.group_id::text,
		       st.title, g.stimulus_title_snapshot
		  FROM exam_questions q
		  LEFT JOIN stimuli st ON st.id = q.stimulus_id
		  LEFT JOIN exam_question_groups g ON g.id = q.group_id
		 WHERE q.exam_id = $1 AND q.tenant_id = $2 AND q.blueprint_slot_id IS NULL
		 ORDER BY q.sort_order, q.created_at`, examID, tenantID)
	if err != nil {
		return []UnlinkedQuestionRow{}, nil
	}
	defer rows.Close()
	out := make([]UnlinkedQuestionRow, 0)
	for rows.Next() {
		var u UnlinkedQuestionRow
		var stimID, groupID, stimTitle, groupTitle sql.NullString
		if err := rows.Scan(&u.ID, &u.Content, &u.QuestionType, &u.Points, &u.SortOrder, &stimID, &groupID, &stimTitle, &groupTitle); err != nil {
			continue
		}
		if stimID.Valid {
			ref := StimulusRef{ID: stimID.String}
			if stimTitle.Valid {
				ref.Title = stimTitle.String
			}
			u.Stimulus = &ref
		}
		if groupID.Valid {
			ref := GroupRef{ID: groupID.String}
			if groupTitle.Valid {
				t := groupTitle.String
				ref.StimulusTitle = &t
			}
			u.Group = &ref
		}
		out = append(out, u)
	}
	return out, nil
}
