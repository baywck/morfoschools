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

func LoadExamBlueprintCompetencyCodes(ctx context.Context, db Queryer, tenantID, examID string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT s.competency_code
		  FROM exam_blueprint_slots s
		  JOIN exam_blueprints b ON b.id = s.exam_blueprint_id
		 WHERE b.exam_id=$1 AND b.tenant_id=$2
		   AND s.competency_code IS NOT NULL
		   AND s.competency_code <> ''
		 ORDER BY s.position ASC`, examID, tenantID)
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

func InferNextCompetencyCode(ctx context.Context, db Queryer, blueprintID string, fallbackPos int) string {
	rows, err := db.QueryContext(ctx, `
		SELECT competency_code
		  FROM exam_blueprint_slots
		 WHERE exam_blueprint_id=$1
		   AND competency_code IS NOT NULL
		   AND competency_code <> ''
		 ORDER BY position ASC`, blueprintID)
	if err != nil {
		return questiondomain.FallbackCompetencyCode(fallbackPos)
	}
	defer rows.Close()
	codes := make([]string, 0, 16)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err == nil {
			codes = append(codes, code)
		}
	}
	return questiondomain.InferNextCompetencyCode(codes, fallbackPos)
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
