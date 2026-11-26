package exams

import (
	"context"

	questiondomain "morfoschools/backend/internal/domain/questions"
)

type AuthoringPolicy struct {
	TenantID      string
	ExamID        string
	UsesKisiKisi  bool
	KDPattern     questiondomain.KDPattern
	QuestionRules questiondomain.QuestionRules
}

func LoadAuthoringPolicy(ctx context.Context, db Queryer, tenantID, examID string) (AuthoringPolicy, error) {
	p := fromQuestionAuthoringPolicy(questiondomain.DefaultAuthoringPolicy(tenantID, examID))
	if examID == "" {
		p.KDPattern = questiondomain.DetectKDPattern(nil)
		return p, nil
	}
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(uses_kisi_kisi,false) FROM exams WHERE id=$1 AND tenant_id=$2`, examID, tenantID).Scan(&p.UsesKisiKisi); err != nil {
		return p, err
	}
	codes, err := LoadExamBlueprintCompetencyCodes(ctx, db, tenantID, examID)
	if err != nil {
		return p, err
	}
	p.KDPattern = questiondomain.DetectKDPattern(codes)
	return p, nil
}

// LoadExamBlueprintCompetencyCodes reads competency codes from the exam's
// questions in item order (ADR-0017: kisi-kisi spec lives on exam_questions).
func LoadExamBlueprintCompetencyCodes(ctx context.Context, db Queryer, tenantID, examID string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT competency_code
		  FROM exam_questions
		 WHERE exam_id=$1 AND tenant_id=$2
		   AND competency_code IS NOT NULL
		   AND competency_code <> ''
		 ORDER BY sort_order ASC, id ASC`, examID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	codes := make([]string, 0, 16)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err == nil {
			codes = append(codes, code)
		}
	}
	return codes, rows.Err()
}

func fromQuestionAuthoringPolicy(p questiondomain.AuthoringPolicy) AuthoringPolicy {
	return AuthoringPolicy{
		TenantID:      p.TenantID,
		ExamID:        p.ExamID,
		UsesKisiKisi:  p.UsesKisiKisi,
		KDPattern:     p.KDPattern,
		QuestionRules: p.QuestionRules,
	}
}
