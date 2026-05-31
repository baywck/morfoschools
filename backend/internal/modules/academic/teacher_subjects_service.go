package academic

import (
	"context"
	"strings"
)

type TeacherSubjectService struct {
	repo *TeacherSubjectRepository
}

func NewTeacherSubjectService(repo *TeacherSubjectRepository) *TeacherSubjectService {
	return &TeacherSubjectService{repo: repo}
}

func (s *TeacherSubjectService) ListSubjects(ctx context.Context, tenantID, teacherID string) ([]SubjectRef, error) {
	return s.repo.ListSubjects(ctx, tenantID, teacherID)
}

func (s *TeacherSubjectService) Assign(ctx context.Context, tenantID, teacherID, subjectID string) error {
	teacherExists, err := s.repo.TeacherExists(ctx, tenantID, teacherID)
	if err != nil {
		return err
	}
	if !teacherExists {
		return NotFoundError{Resource: "teacher"}
	}

	subjectID = strings.TrimSpace(subjectID)
	if subjectID == "" {
		return ValidationError{Fields: map[string]string{"subjectId": "Subject ID is required"}}
	}

	subjectExists, err := s.repo.SubjectExists(ctx, tenantID, subjectID)
	if err != nil {
		return err
	}
	if !subjectExists {
		return ValidationError{Fields: map[string]string{"subjectId": "Subject not found"}}
	}

	return s.repo.Assign(ctx, tenantID, teacherID, subjectID)
}

func (s *TeacherSubjectService) Unassign(ctx context.Context, tenantID, teacherID, subjectID string) error {
	return s.repo.Unassign(ctx, tenantID, teacherID, subjectID)
}
