package app

import (
	"context"

	questiondomain "morfoschools/backend/internal/domain/questions"
	examsmodule "morfoschools/backend/internal/modules/exams"
)

func NormalizeQuestionContent(s string) string { return questiondomain.NormalizeQuestionContent(s) }

func normalizeQuestionContent(s string) string { return questiondomain.NormalizeQuestionContent(s) }

type SimilarQuestionHit = examsmodule.SimilarQuestionHit

func findSimilarQuestion(
	ctx context.Context, db dbExecer, examID, normalized string, threshold float64,
) (id, content string, similarity float64, found bool) {
	return examsmodule.FindSimilarQuestion(ctx, db, examID, normalized, threshold)
}

func findSimilarQuestionsTopK(
	ctx context.Context, db dbExecer, examID, normalized string, threshold float64, k int,
) ([]SimilarQuestionHit, error) {
	return examsmodule.FindSimilarQuestionsTopK(ctx, db, examID, normalized, threshold, k)
}
