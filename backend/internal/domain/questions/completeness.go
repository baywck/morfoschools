package questions

import "strings"

// ADR-0017: a kisi-kisi item and its question are one exam_questions row.
// Completeness is COMPUTED (never a stored flag that can drift): a row has two
// independent axes — content (publishable question) and spec (kisi-kisi
// metadata). Publish BLOCKS on incomplete content and WARNS on incomplete spec.

// ContentInput is the minimal shape needed to judge whether a row carries a
// publishable question. OptionCount/CorrectCount come from exam_question_options
// (correct_count is trigger-maintained on the row).
type ContentInput struct {
	QuestionType string
	Content      string
	OptionCount  int
	CorrectCount int
}

// ContentComplete delegates to ValidatePayload — the single owner of the
// structural rules — by synthesizing the option shape from the counts, so the
// publish gate can never drift from save-time validation. A spec-only row
// (content=”) is intentionally NOT complete.
func ContentComplete(in ContentInput) bool {
	opts := make([]PayloadOption, in.OptionCount)
	for i := 0; i < in.CorrectCount && i < in.OptionCount; i++ {
		opts[i].IsCorrect = true
	}
	// scoringMode "" skips the mode check — completeness is about structure.
	return len(ValidatePayload(in.QuestionType, in.Content, "", opts)) == 0
}

// SpecInput is the kisi-kisi metadata side of a row.
type SpecInput struct {
	ElemenCP           string
	TujuanPembelajaran string
	IndikatorSoal      string
	Indikator          string
	CognitiveLevel     string
}

// SpecComplete reports whether the kisi-kisi spec is meaningfully filled: a CP
// reference (elemen or tujuan pembelajaran), an item indicator, and a cognitive
// level. Difficulty/materi are optional and never block. This is only a WARNING
// signal — kept lenient so it never holds a teacher hostage at publish.
func SpecComplete(in SpecInput) bool {
	has := func(s string) bool { return strings.TrimSpace(s) != "" }
	cpRef := has(in.ElemenCP) || has(in.TujuanPembelajaran)
	indicator := has(in.IndikatorSoal) || has(in.Indikator)
	return cpRef && indicator && has(in.CognitiveLevel)
}
