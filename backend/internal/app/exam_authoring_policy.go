package app

import questiondomain "morfoschools/backend/internal/domain/questions"

type examAuthoringPolicy = questiondomain.AuthoringPolicy
type generatedQuestionRules = questiondomain.QuestionRules

func defaultExamAuthoringPolicy(tenantID, examID string) examAuthoringPolicy {
	return questiondomain.DefaultAuthoringPolicy(tenantID, examID)
}
