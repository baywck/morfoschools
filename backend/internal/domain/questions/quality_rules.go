package questions

import (
	"regexp"
	"strings"

	"morfoschools/backend/internal/domain/curriculum"
)

type QualityIssue struct {
	Code     string                   `json:"code"`
	Severity curriculum.IssueSeverity `json:"severity"`
	Field    string                   `json:"field,omitempty"`
	Message  string                   `json:"message"`
}

type OptionDraft struct {
	Text      string `json:"text"`
	IsCorrect bool   `json:"isCorrect"`
}

type QuestionDraft struct {
	Content        string        `json:"content"`
	QuestionType   string        `json:"questionType"`
	CognitiveLevel string        `json:"cognitiveLevel,omitempty"`
	Stimulus       string        `json:"stimulus,omitempty"`
	Options        []OptionDraft `json:"options,omitempty"`
	Explanation    string        `json:"explanation,omitempty"`
}

type BlueprintSlotDraft struct {
	Position            int    `json:"position"`
	CapaianPembelajaran string `json:"capaianPembelajaran"`
	ElemenCP            string `json:"elemenCp"`
	TujuanPembelajaran  string `json:"tujuanPembelajaran"`
	MateriPokok         string `json:"materiPokok"`
	KelasSemester       string `json:"kelasSemester,omitempty"`
	CognitiveLevel      string `json:"cognitiveLevel"`
	IndikatorSoal       string `json:"indikatorSoal"`
	QuestionType        string `json:"questionType"`
	Points              int    `json:"points,omitempty"`
	SourceConfidence    string `json:"sourceConfidence,omitempty"`
}

var doubleNegativePattern = regexp.MustCompile(`(?i)\b(bukan\s+bukan|tidak\s+.*\s+bukan|bukan\s+.*\s+kecuali)\b`)

func ValidateQuestionQuality(q QuestionDraft, slot *BlueprintSlotDraft) []QualityIssue {
	var issues []QualityIssue
	if strings.TrimSpace(q.Content) == "" {
		issues = append(issues, QualityIssue{Code: "empty_content", Severity: curriculum.IssueError, Field: "content", Message: "Konten soal wajib diisi"})
	}
	level := curriculum.NormalizeCognitiveLevel(q.CognitiveLevel)
	if slot != nil {
		level = curriculum.NormalizeCognitiveLevel(slot.CognitiveLevel)
		if strings.TrimSpace(q.QuestionType) != "" && strings.TrimSpace(slot.QuestionType) != "" && !SameQuestionType(q.QuestionType, slot.QuestionType) {
			issues = append(issues, QualityIssue{Code: "slot_question_type_mismatch", Severity: curriculum.IssueError, Field: "questionType", Message: "Bentuk soal tidak sesuai dengan slot kisi-kisi"})
		}
	}
	if isHOTSLevel(level) && !questionHasStimulus(q, slot) {
		issues = append(issues, QualityIssue{Code: "hots_missing_stimulus", Severity: curriculum.IssueError, Field: "stimulus", Message: "Soal HOTS C4-C6 wajib memiliki stimulus kontekstual"})
	}
	if SameQuestionType(q.QuestionType, "multiple_choice") {
		issues = append(issues, validateMCQDraft(q.Options)...)
	}
	if doubleNegativePattern.MatchString(q.Content) {
		issues = append(issues, QualityIssue{Code: "double_negative", Severity: curriculum.IssueWarning, Field: "content", Message: "Kalimat soal terdeteksi memakai negasi ganda; perjelas bahasa soal"})
	}
	if len([]rune(stripTags(q.Content))) > 700 {
		issues = append(issues, QualityIssue{Code: "long_stem", Severity: curriculum.IssueWarning, Field: "content", Message: "Stem soal cukup panjang; pastikan tetap jelas dan tidak berbelit"})
	}
	if referencesOtherQuestion(q.Content) {
		issues = append(issues, QualityIssue{Code: "not_independent", Severity: curriculum.IssueError, Field: "content", Message: "Soal harus mandiri dan tidak bergantung pada soal lain"})
	}
	return issues
}

func validateMCQDraft(options []OptionDraft) []QualityIssue {
	var issues []QualityIssue
	if len(options) < 2 {
		issues = append(issues, QualityIssue{Code: "mcq_min_options", Severity: curriculum.IssueError, Field: "options", Message: "Pilihan ganda membutuhkan minimal 2 opsi"})
	}
	correct := 0
	seen := map[string]bool{}
	for _, opt := range options {
		text := normalizeOptionText(opt.Text)
		if text == "" {
			issues = append(issues, QualityIssue{Code: "mcq_empty_option", Severity: curriculum.IssueError, Field: "options", Message: "Opsi pilihan ganda tidak boleh kosong"})
			continue
		}
		if seen[text] {
			issues = append(issues, QualityIssue{Code: "mcq_duplicate_option", Severity: curriculum.IssueError, Field: "options", Message: "Opsi pilihan ganda tidak boleh sama/duplikat"})
		}
		seen[text] = true
		if opt.IsCorrect {
			correct++
		}
	}
	if correct != 1 {
		issues = append(issues, QualityIssue{Code: "mcq_one_correct", Severity: curriculum.IssueError, Field: "options", Message: "Pilihan ganda harus memiliki tepat 1 jawaban benar"})
	}
	return issues
}

func isHOTSLevel(level string) bool {
	switch curriculum.NormalizeCognitiveLevel(level) {
	case "C4", "C5", "C6":
		return true
	default:
		return false
	}
}

func questionHasStimulus(q QuestionDraft, slot *BlueprintSlotDraft) bool {
	if strings.TrimSpace(q.Stimulus) != "" || curriculum.HasStimulusPhrase(q.Content) {
		return true
	}
	return slot != nil && curriculum.HasStimulusPhrase(slot.IndikatorSoal)
}

func SameQuestionType(a, b string) bool {
	return NormalizeQuestionType(a) == NormalizeQuestionType(b)
}

func NormalizeQuestionType(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	v = strings.ReplaceAll(v, " ", "_")
	switch v {
	case "pg", "pilihan_ganda", "multiple-choice":
		return "multiple_choice"
	case "bs", "benar_salah", "true-false":
		return "true_false"
	case "isian", "isian_singkat":
		return "short_answer"
	case "uraian":
		return "essay"
	default:
		return v
	}
}

func normalizeOptionText(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(stripTags(s))), " ")
}

func referencesOtherQuestion(s string) bool {
	lower := strings.ToLower(s)
	return strings.Contains(lower, "soal sebelumnya") || strings.Contains(lower, "pertanyaan sebelumnya") || strings.Contains(lower, "soal nomor")
}

func stripTags(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch r {
		case '<':
			inTag = true
		case '>':
			inTag = false
		default:
			if !inTag {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

func HasBlockingQualityIssues(issues []QualityIssue) bool {
	for _, issue := range issues {
		if issue.Severity == curriculum.IssueError {
			return true
		}
	}
	return false
}
