package exams

import curriculummodule "morfoschools/backend/internal/modules/curriculum"

type CurriculumContextResponse = curriculummodule.ExamCurriculumContext

func CurriculumContextErrorCode() string {
	return "curriculum_context_failed"
}

func CurriculumContextErrorMessage() string {
	return "Could not load curriculum context"
}
