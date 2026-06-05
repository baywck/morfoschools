package questions

import "strings"

type PayloadOption struct {
	IsCorrect bool
}

func ValidatePayload(qType, content, scoringMode string, options []PayloadOption) map[string]string {
	errs := map[string]string{}
	if strings.TrimSpace(content) == "" {
		errs["content"] = "Content is required"
	}
	switch qType {
	case "multiple_choice":
		if len(options) < 2 || len(options) > 10 {
			errs["options"] = "Multiple choice requires 2 to 10 options"
		}
		correct := 0
		for _, o := range options {
			if o.IsCorrect {
				correct++
			}
		}
		if correct != 1 {
			errs["options"] = "Multiple choice must have exactly one correct option"
		}
		if scoringMode != "" && scoringMode != "correct_all" && scoringMode != "correct_one" && scoringMode != "percentage" {
			errs["scoringMode"] = "Invalid scoring mode"
		}
	case "true_false":
		if len(options) != 2 {
			errs["options"] = "True/False requires exactly 2 options"
		}
		correct := 0
		for _, o := range options {
			if o.IsCorrect {
				correct++
			}
		}
		if correct != 1 {
			errs["options"] = "True/False must have exactly one correct option"
		}
	case "short_answer", "essay":
		if len(options) > 0 {
			errs["options"] = "This question type does not accept options"
		}
	case "":
		errs["questionType"] = "questionType is required"
	default:
		errs["questionType"] = "Unsupported question type"
	}
	return errs
}
