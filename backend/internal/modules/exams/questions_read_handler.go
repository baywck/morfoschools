package exams

import (
	"database/sql"
	"encoding/json"
	"net/http"
)

type questionStimulusRef struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type questionGroupRef struct {
	ID            string  `json:"id"`
	StimulusTitle *string `json:"stimulusTitle,omitempty"`
}

type QuestionRow struct {
	ID              string               `json:"id"`
	ExamID          string               `json:"examId"`
	SectionID       *string              `json:"sectionId"`
	GroupID         *string              `json:"groupId,omitempty"`
	QuestionType    string               `json:"questionType"`
	Content         string               `json:"content"`
	Explanation     *string              `json:"explanation"`
	CorrectAnswer   *string              `json:"correctAnswer,omitempty"`
	Rubric          json.RawMessage      `json:"rubric,omitempty"`
	Points          float64              `json:"points"`
	SortOrder       int                  `json:"sortOrder"`
	ScoringMode     string               `json:"scoringMode"`
	WrongPenaltyPct *float64             `json:"wrongPenaltyPct,omitempty"`
	ShuffleOpts     *bool                `json:"shuffleOptionsOverride,omitempty"`
	CorrectCount    int                  `json:"correctCount"`
	BlueprintSlotID *string              `json:"blueprintSlotId,omitempty"`
	StimulusID      *string              `json:"stimulusId,omitempty"`
	Slot            *questionSlotRef     `json:"slot,omitempty"`
	Stimulus        *questionStimulusRef `json:"stimulus,omitempty"`
	Group           *questionGroupRef    `json:"group,omitempty"`
	Options         []QuestionOption     `json:"options,omitempty"`
	CreatedAt       string               `json:"createdAt"`
}

type questionSlotRef struct {
	ID                    string  `json:"id"`
	Position              int     `json:"position"`
	CompetencyCode        *string `json:"competencyCode,omitempty"`
	CompetencyDescription *string `json:"competencyDescription,omitempty"`
	Materi                *string `json:"materi,omitempty"`
	Indikator             *string `json:"indikator,omitempty"`
	CPElementID           *string `json:"cpElementId,omitempty"`
	CapaianPembelajaran   *string `json:"capaianPembelajaran,omitempty"`
	ElemenCP              *string `json:"elemenCp,omitempty"`
	TujuanPembelajaran    *string `json:"tujuanPembelajaran,omitempty"`
	MateriPokok           *string `json:"materiPokok,omitempty"`
	Kelas                 *string `json:"kelas,omitempty"`
	Semester              *string `json:"semester,omitempty"`
	IndikatorSoal         *string `json:"indikatorSoal,omitempty"`
	CognitiveLevel        *string `json:"cognitiveLevel,omitempty"`
	Difficulty            *string `json:"difficulty,omitempty"`
	QuestionType          *string `json:"questionType,omitempty"`
	Points                float64 `json:"points"`
	FromTemplate          bool    `json:"fromTemplate"`
}

func (h *Handler) HandleListQuestions(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	examID := r.PathValue("id")
	if !h.deps.RequireExamAccess(w, r, examID, ActionRead) {
		return
	}

	// One round-trip per exam: questions with their options nested via
	// json_agg, ordered by section then sort_order. We also embed the
	// blueprint slot summary when the question is linked to a slot, so
	// the slot-first canvas (Phase 9.6) renders without an N+1 lookup.
	rows, err := h.deps.DB.QueryContext(r.Context(), `
		SELECT q.id, q.exam_id, q.section_id, q.group_id::text, q.question_type, q.content,
		       q.explanation, q.correct_answer, q.rubric,
		       q.points, q.sort_order, q.scoring_mode, q.wrong_penalty_pct,
		       q.shuffle_options_override, q.correct_count, q.created_at,
		       q.blueprint_slot_id::text, q.stimulus_id::text,
		       s.position, s.competency_code, s.competency_description, s.materi, s.indikator,
		       s.cp_element_id::text, s.capaian_pembelajaran, s.elemen_cp, s.tujuan_pembelajaran,
		       s.materi_pokok, s.kelas, s.semester, s.indikator_soal,
		       b.source_template_id::text,
		       st.title,
		       g.stimulus_title_snapshot,
		       COALESCE((
		           SELECT json_agg(
		               json_build_object(
		                   'id', o.id,
		                   'content', o.content,
		                   'isCorrect', o.is_correct,
		                   'sortOrder', o.sort_order,
		                   'pointsWeight', o.points_weight
		               )
		               ORDER BY o.sort_order, o.id
		           )
		             FROM exam_question_options o
		            WHERE o.question_id = q.id
		       ), '[]'::json) AS options
		  FROM exam_questions q
		  LEFT JOIN exam_blueprint_slots s ON s.id = q.blueprint_slot_id
		  LEFT JOIN exam_blueprints b ON b.id = s.exam_blueprint_id
		  LEFT JOIN stimuli st ON st.id = q.stimulus_id
		  LEFT JOIN exam_question_groups g ON g.id = q.group_id
		 WHERE q.exam_id = $1 AND q.tenant_id = $2
		 ORDER BY COALESCE(q.section_id::text, ''), q.sort_order, q.id`,
		examID, tenantID,
	)
	if err != nil {
		h.deps.Logger.Error("list questions failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "questions_lookup_failed", "Could not load questions", r)
		return
	}
	defer rows.Close()

	out := make([]QuestionRow, 0)
	for rows.Next() {
		var q QuestionRow
		var optionsJSON []byte
		var rubricBytes sql.NullString
		var groupID, slotID, stimulusID sql.NullString
		var slotPos sql.NullInt64
		var slotCompCode, slotCompDesc, slotMateri, slotIndikator sql.NullString
		var slotCPElementID, slotCapaian, slotElemen, slotTP, slotMateriPokok, slotKelas, slotSemester, slotIndikatorSoal sql.NullString
		var slotCog, slotDiff, slotQType sql.NullString
		var slotPoints sql.NullFloat64
		var slotTemplateID sql.NullString
		var stimulusTitle sql.NullString
		var groupStimulusTitle sql.NullString
		if err := rows.Scan(
			&q.ID, &q.ExamID, &q.SectionID, &groupID, &q.QuestionType, &q.Content,
			&q.Explanation, &q.CorrectAnswer, &rubricBytes,
			&q.Points, &q.SortOrder, &q.ScoringMode, &q.WrongPenaltyPct,
			&q.ShuffleOpts, &q.CorrectCount, &q.CreatedAt,
			&slotID, &stimulusID,
			&slotPos, &slotCompCode, &slotCompDesc, &slotMateri, &slotIndikator,
			&slotCPElementID, &slotCapaian, &slotElemen, &slotTP,
			&slotMateriPokok, &slotKelas, &slotSemester, &slotIndikatorSoal,
			&slotTemplateID,
			&stimulusTitle,
			&groupStimulusTitle,
			&optionsJSON,
		); err != nil {
			h.deps.Logger.Error("scan question failed", "error", err)
			continue
		}
		if rubricBytes.Valid {
			q.Rubric = json.RawMessage(rubricBytes.String)
		}
		if groupID.Valid {
			gid := groupID.String
			q.GroupID = &gid
			ref := questionGroupRef{ID: gid}
			if groupStimulusTitle.Valid {
				t := groupStimulusTitle.String
				ref.StimulusTitle = &t
			}
			q.Group = &ref
		}
		if slotID.Valid {
			sid := slotID.String
			q.BlueprintSlotID = &sid
			slot := questionSlotRef{ID: sid}
			if slotPos.Valid {
				slot.Position = int(slotPos.Int64)
			}
			if slotCompCode.Valid {
				v := slotCompCode.String
				slot.CompetencyCode = &v
			}
			if slotCompDesc.Valid {
				v := slotCompDesc.String
				slot.CompetencyDescription = &v
			}
			if slotMateri.Valid {
				v := slotMateri.String
				slot.Materi = &v
			}
			if slotIndikator.Valid {
				v := slotIndikator.String
				slot.Indikator = &v
			}
			if slotCPElementID.Valid {
				v := slotCPElementID.String
				slot.CPElementID = &v
			}
			if slotCapaian.Valid {
				v := slotCapaian.String
				slot.CapaianPembelajaran = &v
			}
			if slotElemen.Valid {
				v := slotElemen.String
				slot.ElemenCP = &v
			}
			if slotTP.Valid {
				v := slotTP.String
				slot.TujuanPembelajaran = &v
			}
			if slotMateriPokok.Valid {
				v := slotMateriPokok.String
				slot.MateriPokok = &v
			}
			if slotKelas.Valid {
				v := slotKelas.String
				slot.Kelas = &v
			}
			if slotSemester.Valid {
				v := slotSemester.String
				slot.Semester = &v
			}
			if slotIndikatorSoal.Valid {
				v := slotIndikatorSoal.String
				slot.IndikatorSoal = &v
			}
			if slotCog.Valid {
				v := slotCog.String
				slot.CognitiveLevel = &v
			}
			if slotDiff.Valid {
				v := slotDiff.String
				slot.Difficulty = &v
			}
			if slotQType.Valid {
				v := slotQType.String
				slot.QuestionType = &v
			}
			if slotPoints.Valid {
				slot.Points = slotPoints.Float64
			}
			slot.FromTemplate = slotTemplateID.Valid && slotTemplateID.String != ""
			q.Slot = &slot
		}
		if stimulusID.Valid {
			sid := stimulusID.String
			q.StimulusID = &sid
			ref := questionStimulusRef{ID: sid}
			if stimulusTitle.Valid {
				ref.Title = stimulusTitle.String
			}
			q.Stimulus = &ref
		}
		_ = json.Unmarshal(optionsJSON, &q.Options)
		out = append(out, q)
	}
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

// --- Get single ---

func (h *Handler) HandleGetQuestion(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	qid := r.PathValue("questionId")

	var q QuestionRow
	var rubricBytes sql.NullString
	err := h.deps.DB.QueryRowContext(r.Context(), `
		SELECT id, exam_id, section_id, question_type, content,
		       explanation, correct_answer, rubric,
		       points, sort_order, scoring_mode, wrong_penalty_pct,
		       shuffle_options_override, correct_count, created_at
		  FROM exam_questions
		 WHERE id = $1 AND tenant_id = $2`,
		qid, tenantID,
	).Scan(
		&q.ID, &q.ExamID, &q.SectionID, &q.QuestionType, &q.Content,
		&q.Explanation, &q.CorrectAnswer, &rubricBytes,
		&q.Points, &q.SortOrder, &q.ScoringMode, &q.WrongPenaltyPct,
		&q.ShuffleOpts, &q.CorrectCount, &q.CreatedAt,
	)
	if err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Question not found", r)
		return
	}
	if rubricBytes.Valid {
		q.Rubric = json.RawMessage(rubricBytes.String)
	}

	// Load options separately
	q.Options = h.LoadOptions(r, qid)
	h.deps.WriteJSON(w, http.StatusOK, q)
}

// loadOptions returns ordered options for a question. Used by Get and after
// mutations.
func (h *Handler) LoadOptions(r *http.Request, questionID string) []QuestionOption {
	rows, err := h.deps.DB.QueryContext(r.Context(), `
		SELECT id, content, is_correct, sort_order, points_weight
		  FROM exam_question_options
		 WHERE question_id = $1
		 ORDER BY sort_order, id`,
		questionID,
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := make([]QuestionOption, 0)
	for rows.Next() {
		var o QuestionOption
		if err := rows.Scan(&o.ID, &o.Content, &o.IsCorrect, &o.SortOrder, &o.PointsWeight); err == nil {
			out = append(out, o)
		}
	}
	return out
}

// --- Create question ---
