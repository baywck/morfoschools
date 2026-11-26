package exams

import (
	"database/sql"
	"encoding/json"
	"net/http"

	questionsdomain "morfoschools/backend/internal/domain/questions"
)

func nsStr(ns sql.NullString) string {
	if ns.Valid {
		return ns.String
	}
	return ""
}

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
	// ADR-0017 computed completeness (never stored): drives publish gate + UI badges.
	ContentComplete bool `json:"contentComplete"`
	SpecComplete    bool `json:"specComplete"`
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
		       q.stimulus_id::text,
		       q.competency_code, q.competency_description, q.materi, q.indikator,
		       q.cp_element_id::text, q.capaian_pembelajaran, q.elemen_cp, q.tujuan_pembelajaran,
		       q.materi_pokok, q.kelas, q.semester, q.indikator_soal,
		       q.cognitive_level, q.difficulty,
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
		  LEFT JOIN exam_blueprints b ON b.exam_id = q.exam_id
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
		var groupID, stimulusID sql.NullString
		var slotCompCode, slotCompDesc, slotMateri, slotIndikator sql.NullString
		var slotCPElementID, slotCapaian, slotElemen, slotTP, slotMateriPokok, slotKelas, slotSemester, slotIndikatorSoal sql.NullString
		var slotCog, slotDiff sql.NullString
		var slotTemplateID sql.NullString
		var stimulusTitle sql.NullString
		var groupStimulusTitle sql.NullString
		if err := rows.Scan(
			&q.ID, &q.ExamID, &q.SectionID, &groupID, &q.QuestionType, &q.Content,
			&q.Explanation, &q.CorrectAnswer, &rubricBytes,
			&q.Points, &q.SortOrder, &q.ScoringMode, &q.WrongPenaltyPct,
			&q.ShuffleOpts, &q.CorrectCount, &q.CreatedAt,
			&stimulusID,
			&slotCompCode, &slotCompDesc, &slotMateri, &slotIndikator,
			&slotCPElementID, &slotCapaian, &slotElemen, &slotTP,
			&slotMateriPokok, &slotKelas, &slotSemester, &slotIndikatorSoal,
			&slotCog, &slotDiff,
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
		// ADR-0017: kisi-kisi spec lives on the same row. Expose it as the
		// question's `slot` mirror (self-referential) so the existing frontend
		// accordion keeps rendering, but only when the row actually carries spec.
		// This condition is the Go twin of blueprintsmodule.HasKisiSpec — keep
		// the two column sets identical (delete semantics depend on it).
		if slotCPElementID.Valid || slotElemen.Valid || slotTP.Valid || slotMateriPokok.Valid ||
			slotIndikatorSoal.Valid || slotCog.Valid || slotCompCode.Valid {
			q.BlueprintSlotID = &q.ID
			slot := questionSlotRef{ID: q.ID, Position: q.SortOrder}
			setStr := func(dst **string, ns sql.NullString) {
				if ns.Valid {
					v := ns.String
					*dst = &v
				}
			}
			setStr(&slot.CompetencyCode, slotCompCode)
			setStr(&slot.CompetencyDescription, slotCompDesc)
			setStr(&slot.Materi, slotMateri)
			setStr(&slot.Indikator, slotIndikator)
			setStr(&slot.CPElementID, slotCPElementID)
			setStr(&slot.CapaianPembelajaran, slotCapaian)
			setStr(&slot.ElemenCP, slotElemen)
			setStr(&slot.TujuanPembelajaran, slotTP)
			setStr(&slot.MateriPokok, slotMateriPokok)
			setStr(&slot.Kelas, slotKelas)
			setStr(&slot.Semester, slotSemester)
			setStr(&slot.IndikatorSoal, slotIndikatorSoal)
			setStr(&slot.CognitiveLevel, slotCog)
			setStr(&slot.Difficulty, slotDiff)
			qt := q.QuestionType
			slot.QuestionType = &qt
			slot.Points = q.Points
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
		correct := 0
		for _, o := range q.Options {
			if o.IsCorrect {
				correct++
			}
		}
		q.ContentComplete = questionsdomain.ContentComplete(questionsdomain.ContentInput{
			QuestionType: q.QuestionType,
			Content:      q.Content,
			OptionCount:  len(q.Options),
			CorrectCount: correct,
		})
		q.SpecComplete = questionsdomain.SpecComplete(questionsdomain.SpecInput{
			ElemenCP:           nsStr(slotElemen),
			TujuanPembelajaran: nsStr(slotTP),
			IndikatorSoal:      nsStr(slotIndikatorSoal),
			Indikator:          nsStr(slotIndikator),
			CognitiveLevel:     nsStr(slotCog),
		})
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
