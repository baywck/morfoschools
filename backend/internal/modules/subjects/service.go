package subjects

import (
	"context"
	"strings"

	domainsubjects "morfoschools/backend/internal/domain/subjects"
)

type ValidationError struct {
	Fields map[string]string
}

func (e ValidationError) Error() string { return "validation failed" }

type NotFoundError struct{}

func (e NotFoundError) Error() string { return "subject not found" }

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, tenantID string, filter ListFilter) ([]SubjectRow, int, error) {
	total, err := s.repo.Count(ctx, tenantID, filter)
	if err != nil {
		return nil, 0, err
	}
	subjects, err := s.repo.List(ctx, tenantID, filter)
	if err != nil {
		return nil, 0, err
	}
	return subjects, total, nil
}

func (s *Service) Create(ctx context.Context, tenantID string, input CreateInput) (CreatedSubject, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	if input.Name == "" {
		return CreatedSubject{}, ValidationError{Fields: map[string]string{"name": "Name is required"}}
	}
	code := domainsubjects.SlugifyName(input.Name)
	exists, err := s.repo.ActiveNameOrCodeExists(ctx, tenantID, input.Name, code)
	if err != nil {
		return CreatedSubject{}, err
	}
	if exists {
		return CreatedSubject{}, ValidationError{Fields: map[string]string{"name": "Subject already exists"}}
	}
	return s.repo.Create(ctx, tenantID, input, code)
}

func (s *Service) Update(ctx context.Context, tenantID, subjectID string, input UpdateInput) error {
	exists, err := s.repo.Exists(ctx, tenantID, subjectID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{}
	}

	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" {
			return ValidationError{Fields: map[string]string{"name": "Name is required"}}
		}
		code := domainsubjects.SlugifyName(name)
		duplicate, err := s.repo.ActiveNameOrCodeExistsExcept(ctx, tenantID, subjectID, name, code)
		if err != nil {
			return err
		}
		if duplicate {
			return ValidationError{Fields: map[string]string{"name": "Subject already exists"}}
		}
		if err := s.repo.UpdateName(ctx, subjectID, name, code); err != nil {
			return err
		}
	}
	if input.Description != nil {
		if err := s.repo.UpdateDescription(ctx, subjectID, *input.Description); err != nil {
			return err
		}
	}
	if input.Status != nil {
		if err := s.repo.UpdateStatus(ctx, subjectID, *input.Status); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Archive(ctx context.Context, tenantID, subjectID string) error {
	exists, err := s.repo.Exists(ctx, tenantID, subjectID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{}
	}
	return s.repo.Archive(ctx, subjectID)
}

func (s *Service) ListTeachers(ctx context.Context, tenantID, subjectID string) ([]TeacherRef, error) {
	return s.repo.ListTeachers(ctx, tenantID, subjectID)
}
