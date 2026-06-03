package exams

import (
	"context"
	"net/http"

	curriculummodule "morfoschools/backend/internal/modules/curriculum"
)

func EnsureCurriculumContextWithClient(ctx context.Context, examsDB Queryer, curriculumDB curriculummodule.Queryer, client *http.Client, tenantID, examID string) (curriculummodule.ExamCurriculumContext, error) {
	info, err := LoadCurriculumContextExamInfo(ctx, examsDB, tenantID, examID)
	if err != nil {
		return curriculummodule.ExamCurriculumContext{}, err
	}
	var subjectID *string
	if info.SubjectID.Valid {
		subjectID = &info.SubjectID.String
	}
	return curriculummodule.EnsureExamCurriculumContext(ctx, curriculumDB, client, curriculummodule.ExamCurriculumContextInput{
		SubjectID:    subjectID,
		SubjectName:  info.SubjectName,
		SubjectCode:  info.SubjectCode,
		GradeLevel:   info.GradeLevel,
		UsesKisiKisi: info.UsesKisiKisi,
	})
}
