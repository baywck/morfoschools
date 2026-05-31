package academic

import (
	"context"
	"strings"
)

type GradeLevelValidator func(ctx context.Context, tenantID, gradeLevel string) map[string]string

type ClassSectionService struct {
	repo               *ClassSectionRepository
	validateGradeLevel GradeLevelValidator
}

func NewClassSectionService(repo *ClassSectionRepository, validateGradeLevel GradeLevelValidator) *ClassSectionService {
	return &ClassSectionService{repo: repo, validateGradeLevel: validateGradeLevel}
}

func (s *ClassSectionService) List(ctx context.Context, tenantID string, filter ClassSectionListFilter) ([]ClassSectionRow, int, error) {
	total, err := s.repo.Count(ctx, tenantID, filter)
	if err != nil {
		return nil, 0, err
	}
	sections, err := s.repo.List(ctx, tenantID, filter)
	if err != nil {
		return nil, 0, err
	}
	return sections, total, nil
}

func (s *ClassSectionService) Create(ctx context.Context, tenantID string, input CreateClassSectionInput) (CreatedClassSection, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.GradeLevel = strings.TrimSpace(input.GradeLevel)
	input.AcademicYearID = strings.TrimSpace(input.AcademicYearID)

	fields := map[string]string{}
	if input.Name == "" {
		fields["name"] = "Name is required"
	}
	if input.GradeLevel == "" {
		fields["gradeLevel"] = "Grade level is required"
	}
	if input.AcademicYearID == "" {
		fields["academicYearId"] = "Academic year is required"
	}
	for key, message := range s.validateTenantGradeLevel(ctx, tenantID, input.GradeLevel) {
		fields[key] = message
	}
	if len(fields) > 0 {
		return CreatedClassSection{}, ValidationError{Fields: fields}
	}

	if input.HomeroomTeacherID != nil && *input.HomeroomTeacherID != "" {
		teacherExists, err := s.repo.TeacherExists(ctx, tenantID, *input.HomeroomTeacherID)
		if err != nil {
			return CreatedClassSection{}, err
		}
		if !teacherExists {
			return CreatedClassSection{}, ValidationError{Fields: map[string]string{"homeroomTeacherId": "Teacher not found"}}
		}
	}

	return s.repo.Create(ctx, tenantID, input)
}

func (s *ClassSectionService) Update(ctx context.Context, tenantID, sectionID string, input UpdateClassSectionInput) error {
	exists, err := s.repo.Exists(ctx, tenantID, sectionID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{Resource: "class section"}
	}

	if input.Name != nil {
		if err := s.repo.UpdateName(ctx, sectionID, *input.Name); err != nil {
			return err
		}
	}
	if input.GradeLevel != nil {
		gradeLevel := strings.TrimSpace(*input.GradeLevel)
		if fields := s.validateTenantGradeLevel(ctx, tenantID, gradeLevel); len(fields) > 0 {
			return ValidationError{Fields: fields}
		}
		if err := s.repo.UpdateGradeLevel(ctx, sectionID, gradeLevel); err != nil {
			return err
		}
	}
	if input.HomeroomTeacherID != nil {
		if *input.HomeroomTeacherID != "" {
			teacherExists, err := s.repo.TeacherExists(ctx, tenantID, *input.HomeroomTeacherID)
			if err != nil {
				return err
			}
			if !teacherExists {
				return ValidationError{Fields: map[string]string{"homeroomTeacherId": "Teacher not found"}}
			}
		}
		if err := s.repo.UpdateHomeroomTeacher(ctx, sectionID, input.HomeroomTeacherID); err != nil {
			return err
		}
	}
	if input.Capacity != nil {
		if err := s.repo.UpdateCapacity(ctx, sectionID, *input.Capacity); err != nil {
			return err
		}
	}
	if input.Status != nil {
		if err := s.repo.UpdateStatus(ctx, sectionID, *input.Status); err != nil {
			return err
		}
	}
	return nil
}

func (s *ClassSectionService) Archive(ctx context.Context, tenantID, sectionID string) error {
	exists, err := s.repo.Exists(ctx, tenantID, sectionID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{Resource: "class section"}
	}
	return s.repo.Archive(ctx, sectionID)
}

func (s *ClassSectionService) validateTenantGradeLevel(ctx context.Context, tenantID, gradeLevel string) map[string]string {
	if s.validateGradeLevel == nil {
		return nil
	}
	return s.validateGradeLevel(ctx, tenantID, gradeLevel)
}
