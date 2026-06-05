package exams

import "testing"

func TestValidateQuestionPayloadAllowsFourMCQOptionsAndRequiresOneCorrect(t *testing.T) {
	four := []QuestionOption{{Content: "A", IsCorrect: true}, {Content: "B"}, {Content: "C"}, {Content: "D"}}
	if errs := ValidateQuestionPayload("multiple_choice", "Disajikan konteks yang cukup panjang. Peserta didik memilih jawaban.", "", four); len(errs) > 0 {
		t.Fatalf("expected four-option MCQ to be valid, got %#v", errs)
	}
	fiveTwoCorrect := append(four, QuestionOption{Content: "E", IsCorrect: true})
	if errs := ValidateQuestionPayload("multiple_choice", "Disajikan konteks yang cukup panjang. Peserta didik memilih jawaban.", "", fiveTwoCorrect); errs["options"] == "" {
		t.Fatalf("expected exactly-one-correct validation error, got %#v", errs)
	}
}

func TestValidateQuestionPayload_MultipleChoice(t *testing.T) {
	cases := []struct {
		name    string
		options []QuestionOption
		mode    string
		wantErr string
	}{
		{"valid four-option mcq with one correct", []QuestionOption{{Content: "A", IsCorrect: true}, {Content: "B"}, {Content: "C"}, {Content: "D"}}, "correct_all", ""},
		{"valid five-option mcq with one correct", []QuestionOption{{Content: "A", IsCorrect: true}, {Content: "B"}, {Content: "C"}, {Content: "D"}, {Content: "E"}}, "correct_all", ""},
		{"multiple correct is invalid", []QuestionOption{{Content: "A", IsCorrect: true}, {Content: "B", IsCorrect: true}, {Content: "C"}, {Content: "D"}, {Content: "E"}}, "percentage", "options"},
		{"too few options", []QuestionOption{{Content: "Only one", IsCorrect: true}}, "", "options"},
		{"no correct option", []QuestionOption{{Content: "A"}, {Content: "B"}, {Content: "C"}, {Content: "D"}, {Content: "E"}}, "", "options"},
		{"invalid scoring mode", []QuestionOption{{Content: "A", IsCorrect: true}, {Content: "B"}, {Content: "C"}, {Content: "D"}, {Content: "E"}}, "weird_mode", "scoringMode"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			errs := ValidateQuestionPayload("multiple_choice", "Q?", c.mode, c.options)
			_, has := errs[c.wantErr]
			if c.wantErr == "" && len(errs) > 0 {
				t.Errorf("expected clean, got %v", errs)
			}
			if c.wantErr != "" && !has {
				t.Errorf("expected error key %q, got keys %v", c.wantErr, errs)
			}
		})
	}
}

func TestValidateQuestionPayload_TrueFalse(t *testing.T) {
	clean := ValidateQuestionPayload("true_false", "Statement", "", []QuestionOption{{Content: "True", IsCorrect: true}, {Content: "False"}})
	if len(clean) > 0 {
		t.Errorf("expected clean true_false, got %v", clean)
	}
	wrongCount := ValidateQuestionPayload("true_false", "Q", "", []QuestionOption{{Content: "True", IsCorrect: true}})
	if _, ok := wrongCount["options"]; !ok {
		t.Errorf("expected options error for 1-option true_false, got %v", wrongCount)
	}
	bothCorrect := ValidateQuestionPayload("true_false", "Q", "", []QuestionOption{{Content: "True", IsCorrect: true}, {Content: "False", IsCorrect: true}})
	if _, ok := bothCorrect["options"]; !ok {
		t.Errorf("expected options error when both true_false marked correct")
	}
}

func TestValidateQuestionPayload_FreeText(t *testing.T) {
	for _, qType := range []string{"short_answer", "essay"} {
		t.Run(qType, func(t *testing.T) {
			clean := ValidateQuestionPayload(qType, "Explain RBAC.", "", nil)
			if len(clean) > 0 {
				t.Errorf("expected clean %s, got %v", qType, clean)
			}
			rejectsOptions := ValidateQuestionPayload(qType, "Q", "", []QuestionOption{{Content: "should not exist"}})
			if _, ok := rejectsOptions["options"]; !ok {
				t.Errorf("expected %s to reject options, got %v", qType, rejectsOptions)
			}
		})
	}
}

func TestValidateQuestionPayload_RequiresContent(t *testing.T) {
	errs := ValidateQuestionPayload("essay", "   ", "", nil)
	if _, ok := errs["content"]; !ok {
		t.Errorf("expected content error for whitespace-only, got %v", errs)
	}
}

func TestPostStateValidation_MCQAddBeyondMax(t *testing.T) {
	existing := make([]QuestionOption, 10)
	for i := range existing {
		existing[i] = QuestionOption{Content: "opt", IsCorrect: i == 0}
	}
	simulated := append(existing, QuestionOption{Content: "11th"})
	if errs := ValidateQuestionPayload("multiple_choice", "Q?", "correct_all", simulated); errs["options"] == "" {
		t.Errorf("expected options error for 11th option, got %v", errs)
	}
}

func TestPostStateValidation_MCQDeleteBelowMin(t *testing.T) {
	simulated := []QuestionOption{{ID: "a", Content: "A", IsCorrect: true}}
	if errs := ValidateQuestionPayload("multiple_choice", "Q?", "correct_all", simulated); errs["options"] == "" {
		t.Errorf("expected options error after delete to 1 option, got %v", errs)
	}
}

func TestPostStateValidation_MCQRemoveLastCorrect(t *testing.T) {
	simulated := []QuestionOption{{ID: "a", Content: "A"}, {ID: "b", Content: "B"}}
	if errs := ValidateQuestionPayload("multiple_choice", "Q?", "correct_all", simulated); errs["options"] == "" {
		t.Errorf("expected options error after removing last correct, got %v", errs)
	}
}

func TestPostStateValidation_TrueFalseFlipBothCorrect(t *testing.T) {
	simulated := []QuestionOption{{ID: "a", Content: "True", IsCorrect: true}, {ID: "b", Content: "False", IsCorrect: true}}
	if errs := ValidateQuestionPayload("true_false", "Q?", "", simulated); errs["options"] == "" {
		t.Errorf("expected options error for 2-correct true_false, got %v", errs)
	}
}
