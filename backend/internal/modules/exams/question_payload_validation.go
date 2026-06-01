package exams

import questionsdomain "morfoschools/backend/internal/domain/questions"

func validateQuestionPayload(qType, content, scoringMode string, options []QuestionOption) map[string]string {
	converted := make([]questionsdomain.PayloadOption, 0, len(options))
	for _, option := range options {
		converted = append(converted, questionsdomain.PayloadOption{IsCorrect: option.IsCorrect})
	}
	return questionsdomain.ValidatePayload(qType, content, scoringMode, converted)
}
