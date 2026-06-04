package questions

import "testing"

func TestValidateGeneratedQuestionDraft_WarnsShortStandaloneStem(t *testing.T) {
	policy := DefaultAuthoringPolicy("tenant", "exam")
	issues := ValidateGeneratedQuestionDraft(policy.QuestionRules, GeneratedQuestionDraft{QuestionType: "multiple_choice", Content: "Apa makna demokrasi Pancasila?", Explanation: "Demokrasi Pancasila menekankan musyawarah dan keadilan.", Options: []QuestionOptionDraft{{Content: "Musyawarah", IsCorrect: true}, {Content: "Otoritarianisme"}, {Content: "Monarki absolut"}, {Content: "Anarki"}}})
	if !hasAuthoringIssue(issues, "content", "warning") {
		t.Fatalf("expected warning for short standalone stem, got %#v", issues)
	}
}

func TestValidateGeneratedQuestionDraft_GroupedStemMayBeShort(t *testing.T) {
	policy := DefaultAuthoringPolicy("tenant", "exam")
	issues := ValidateGeneratedQuestionDraft(policy.QuestionRules, GeneratedQuestionDraft{QuestionType: "multiple_choice", Content: "Simpulan paling tepat adalah...", Explanation: "Jawaban menuntut analisis stimulus kelompok.", Grouped: true, Options: []QuestionOptionDraft{{Content: "A", IsCorrect: true}, {Content: "B"}, {Content: "C"}, {Content: "D"}}})
	if hasAuthoringIssue(issues, "content", "warning") {
		t.Fatalf("did not expect short-stem warning for grouped question, got %#v", issues)
	}
}

func TestValidateGeneratedQuestionDraft_MCQRequiresExactlyOneCorrect(t *testing.T) {
	policy := DefaultAuthoringPolicy("tenant", "exam")
	issues := ValidateGeneratedQuestionDraft(policy.QuestionRules, GeneratedQuestionDraft{QuestionType: "multiple_choice", Content: "Dalam suatu kasus pelanggaran HAM di sekolah, OSIS mengusulkan musyawarah dengan semua pihak. Keputusan perlu mempertimbangkan hak korban dan kewajiban pelaku. Pendekatan mana yang paling sesuai dengan nilai Pancasila?", Explanation: "Pembahasan singkat.", Options: []QuestionOptionDraft{{Content: "A", IsCorrect: true}, {Content: "B", IsCorrect: true}, {Content: "C"}, {Content: "D"}}})
	if !hasAuthoringIssue(issues, "options", "error") {
		t.Fatalf("expected error for multiple correct options, got %#v", issues)
	}
}

func hasAuthoringIssue(issues []AuthoringValidationIssue, field, severity string) bool {
	for _, issue := range issues {
		if issue.Field == field && issue.Severity == severity {
			return true
		}
	}
	return false
}
