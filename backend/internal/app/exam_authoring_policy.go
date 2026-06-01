package app

import (
	"context"
	"database/sql"

	questiondomain "morfoschools/backend/internal/domain/questions"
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
	p := defaultExamAuthoringPolicy(tenantID, examID)
	if examID == "" {
		p.KDPattern = detectKDPattern(nil)
		return p, nil
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(uses_kisi_kisi,false) FROM exams WHERE id=$1 AND tenant_id=$2`, examID, tenantID).Scan(&p.UsesKisiKisi); err != nil {
		return p, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT s.competency_code
		  FROM exam_blueprint_slots s
		  JOIN exam_blueprints b ON b.id = s.exam_blueprint_id
		 WHERE b.exam_id=$1 AND b.tenant_id=$2
		   AND s.competency_code IS NOT NULL
		   AND s.competency_code <> ''
		 ORDER BY s.position ASC`, examID, tenantID)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	codes := make([]string, 0, 16)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err == nil {
			codes = append(codes, code)
		}
	}
	p.KDPattern = detectKDPattern(codes)
	return p, nil
}

func detectKDPattern(codes []string) kdPattern {
	return questiondomain.DetectKDPattern(codes)
}

func (p examAuthoringPolicy) nextCompetencyCode(fallbackPos int) string {
	return questiondomain.AuthoringPolicy{KDPattern: p.KDPattern}.NextCompetencyCode(fallbackPos)
}

func inferNextCompetencyCodeTx(ctx context.Context, tx *sql.Tx, blueprintID string, fallbackPos int) string {
	rows, err := tx.QueryContext(ctx, `
		SELECT competency_code
		  FROM exam_blueprint_slots
		 WHERE exam_blueprint_id=$1
		   AND competency_code IS NOT NULL
		   AND competency_code <> ''
		 ORDER BY position ASC`, blueprintID)
	if err != nil {
		return fallbackCompetencyCode(fallbackPos)
	}
	defer rows.Close()
	codes := make([]string, 0, 16)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err == nil {
			codes = append(codes, code)
		}
	}
	return inferNextCompetencyCode(codes, fallbackPos)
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
