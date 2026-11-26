package exams

import (
	"encoding/json"
	"strconv"
)

type QuestionUpdatePatch struct {
	SectionID       *string
	GroupID         *string
	StimulusID      *string
	QuestionType    *string
	EffectiveType   string
	CurrentType     string
	Content         *string
	ContentHash     string
	ContentNorm     string
	Explanation     *string
	CorrectAnswer   *string
	Rubric          *json.RawMessage
	Points          *float64
	SortOrder       *int
	ScoringMode     *string
	WrongPenaltyPct *float64
	ShuffleOpts     *bool
	// Kisi-kisi spec columns (ADR-0017: same row as the question).
	CPElementID         *string
	CapaianPembelajaran *string
	ElemenCP            *string
	TujuanPembelajaran  *string
	MateriPokok         *string
	Kelas               *string
	Semester            *string
	IndikatorSoal       *string
	CognitiveLevel      *string
	Difficulty          *string
	CompetencyCode      *string
	CompetencyDesc      *string
	Materi              *string
	Indikator           *string
}

func BuildQuestionUpdateSQL(questionID, tenantID string, p QuestionUpdatePatch) (string, []any) {
	parts := []string{"updated_at = now()"}
	args := []any{}
	idx := 1
	add := func(col string, val any) {
		parts = append(parts, col+" = $"+strconv.Itoa(idx))
		args = append(args, val)
		idx++
	}
	addNullableString := func(col string, val *string) {
		if val == nil {
			return
		}
		if *val == "" {
			parts = append(parts, col+" = NULL")
		} else {
			add(col, *val)
		}
	}
	addNullableString("section_id", p.SectionID)
	if p.Content != nil {
		add("content", *p.Content)
		add("content_hash", p.ContentHash)
		add("content_normalized", p.ContentNorm)
	}
	addNullableString("explanation", p.Explanation)
	addNullableString("correct_answer", p.CorrectAnswer)
	if p.Rubric != nil {
		if len(*p.Rubric) == 0 || string(*p.Rubric) == "null" {
			parts = append(parts, "rubric = NULL")
		} else {
			add("rubric", string(*p.Rubric))
		}
	}
	if p.Points != nil {
		add("points", *p.Points)
	}
	if p.SortOrder != nil {
		add("sort_order", *p.SortOrder)
	}
	if p.ScoringMode != nil {
		add("scoring_mode", *p.ScoringMode)
	}
	if p.WrongPenaltyPct != nil {
		add("wrong_penalty_pct", *p.WrongPenaltyPct)
	}
	if p.ShuffleOpts != nil {
		add("shuffle_options_override", *p.ShuffleOpts)
	}
	if p.QuestionType != nil && *p.QuestionType != "" && p.EffectiveType != p.CurrentType {
		add("question_type", p.EffectiveType)
	}
	addNullableString("stimulus_id", p.StimulusID)
	addNullableString("group_id", p.GroupID)
	// Kisi-kisi spec (same row).
	addNullableString("cp_element_id", p.CPElementID)
	addNullableString("capaian_pembelajaran", p.CapaianPembelajaran)
	addNullableString("elemen_cp", p.ElemenCP)
	addNullableString("tujuan_pembelajaran", p.TujuanPembelajaran)
	addNullableString("materi_pokok", p.MateriPokok)
	addNullableString("kelas", p.Kelas)
	addNullableString("semester", p.Semester)
	addNullableString("indikator_soal", p.IndikatorSoal)
	addNullableString("cognitive_level", p.CognitiveLevel)
	addNullableString("difficulty", p.Difficulty)
	addNullableString("competency_code", p.CompetencyCode)
	addNullableString("competency_description", p.CompetencyDesc)
	addNullableString("materi", p.Materi)
	addNullableString("indikator", p.Indikator)
	if len(parts) == 1 { // only "updated_at = now()"
		return "", nil
	}
	q := "UPDATE exam_questions SET " + joinComma(parts) + " WHERE id = $" + strconv.Itoa(idx) + " AND tenant_id = $" + strconv.Itoa(idx+1)
	args = append(args, questionID, tenantID)
	return q, args
}
