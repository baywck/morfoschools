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
	BlueprintSlotID *string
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
	addNullableString("blueprint_slot_id", p.BlueprintSlotID)
	addNullableString("stimulus_id", p.StimulusID)
	addNullableString("group_id", p.GroupID)
	if len(args) == 0 && p.SectionID == nil && p.BlueprintSlotID == nil && p.StimulusID == nil && p.GroupID == nil {
		return "", nil
	}
	q := "UPDATE exam_questions SET " + joinComma(parts) + " WHERE id = $" + strconv.Itoa(idx) + " AND tenant_id = $" + strconv.Itoa(idx+1)
	args = append(args, questionID, tenantID)
	return q, args
}
