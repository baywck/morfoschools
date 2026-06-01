package app

import (
	"context"
	"database/sql"

	questiondomain "morfoschools/backend/internal/domain/questions"
	examsmodule "morfoschools/backend/internal/modules/exams"
)

const (
	kdPatternNumericDot = questiondomain.KDPatternNumericDot
	kdPatternUnknown    = questiondomain.KDPatternUnknown
)

type examAuthoringPolicy struct {
	TenantID      string
	ExamID        string
	UsesKisiKisi  bool
	KDPattern     kdPattern
	QuestionRules generatedQuestionRules
}

type kdPattern = questiondomain.KDPattern
type generatedQuestionRules = questiondomain.QuestionRules

func defaultExamAuthoringPolicy(tenantID, examID string) examAuthoringPolicy {
	return fromDomainAuthoringPolicy(questiondomain.DefaultAuthoringPolicy(tenantID, examID))
}

func loadExamAuthoringPolicy(ctx context.Context, tx *sql.Tx, tenantID, examID string) (examAuthoringPolicy, error) {
	p, err := examsmodule.LoadAuthoringPolicy(ctx, tx, tenantID, examID)
	return examAuthoringPolicy{
		TenantID:      p.TenantID,
		ExamID:        p.ExamID,
		UsesKisiKisi:  p.UsesKisiKisi,
		KDPattern:     p.KDPattern,
		QuestionRules: p.QuestionRules,
	}, err
}

func detectKDPattern(codes []string) kdPattern {
	return questiondomain.DetectKDPattern(codes)
}

func (p examAuthoringPolicy) nextCompetencyCode(fallbackPos int) string {
	return questiondomain.AuthoringPolicy{KDPattern: p.KDPattern}.NextCompetencyCode(fallbackPos)
}

func inferNextCompetencyCodeTx(ctx context.Context, tx *sql.Tx, blueprintID string, fallbackPos int) string {
	return examsmodule.InferNextCompetencyCode(ctx, tx, blueprintID, fallbackPos)
}

func inferNextCompetencyCode(codes []string, fallbackPos int) string {
	return questiondomain.InferNextCompetencyCode(codes, fallbackPos)
}

func fallbackCompetencyCode(pos int) string {
	return questiondomain.FallbackCompetencyCode(pos)
}

func fromDomainAuthoringPolicy(p questiondomain.AuthoringPolicy) examAuthoringPolicy {
	return examAuthoringPolicy{
		TenantID:      p.TenantID,
		ExamID:        p.ExamID,
		UsesKisiKisi:  p.UsesKisiKisi,
		KDPattern:     p.KDPattern,
		QuestionRules: p.QuestionRules,
	}
}
