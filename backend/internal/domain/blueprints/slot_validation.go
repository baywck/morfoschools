package blueprints

import (
	"strings"
)

func ValidateMerdekaSlotPayload(p SlotPayload) map[string]string {
	errs := map[string]string{}
	if p.CognitiveLevel != nil && strings.TrimSpace(*p.CognitiveLevel) != "" {
		switch strings.TrimSpace(*p.CognitiveLevel) {
		case "C1", "C2", "C3", "C4", "C5", "C6":
		default:
			errs["cognitiveLevel"] = "Must be C1..C6"
		}
	}
	if p.Difficulty != nil && strings.TrimSpace(*p.Difficulty) != "" {
		switch strings.TrimSpace(*p.Difficulty) {
		case "mudah", "sedang", "sulit":
		default:
			errs["difficulty"] = "Must be mudah/sedang/sulit"
		}
	}
	if p.QuestionType != nil && strings.TrimSpace(*p.QuestionType) != "" {
		switch strings.TrimSpace(*p.QuestionType) {
		case "multiple_choice", "true_false", "short_answer", "essay":
		default:
			errs["questionType"] = "Must be multiple_choice/true_false/short_answer/essay"
		}
	}
	if p.Points != nil && *p.Points < 0 {
		errs["points"] = "Must be non-negative"
	}
	if p.Kelas != nil {
		v := strings.TrimSpace(*p.Kelas)
		if v != "" && !isValidGradeLevel(v) {
			errs["kelas"] = "Kelas harus 1-12"
		}
	}
	if p.Semester != nil {
		switch strings.TrimSpace(*p.Semester) {
		case "", "1", "2", "ganjil", "genap", "Ganjil", "Genap":
		default:
			errs["semester"] = "Semester harus 1/2 atau ganjil/genap"
		}
	}
	return errs
}

func isValidGradeLevel(value string) bool {
	switch strings.TrimSpace(value) {
	case "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12":
		return true
	default:
		return false
	}
}
