package exams

import (
	"context"
	"database/sql"
)

type CurriculumContextExamInfo struct {
	SubjectID    sql.NullString
	SubjectName  string
	SubjectCode  string
	GradeLevel   string
	UsesKisiKisi bool
}

func LoadCurriculumContextExamInfo(ctx context.Context, db Queryer, tenantID, examID string) (CurriculumContextExamInfo, error) {
	var info CurriculumContextExamInfo
	err := db.QueryRowContext(ctx, `
		SELECT e.subject_id::text, COALESCE(s.name,''), COALESCE(s.code,''), COALESCE(e.grade_level,''), e.uses_kisi_kisi
		FROM exams e
		LEFT JOIN subjects s ON s.id = e.subject_id
		WHERE e.id = $1 AND e.tenant_id = $2`, examID, tenantID,
	).Scan(&info.SubjectID, &info.SubjectName, &info.SubjectCode, &info.GradeLevel, &info.UsesKisiKisi)
	return info, err
}
