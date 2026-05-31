package academic

import (
	"context"
	"strings"
)

type ValidationError struct {
	Fields map[string]string
}

func (e ValidationError) Error() string { return "validation failed" }

type NotFoundError struct {
	Resource string
}

func (e NotFoundError) Error() string { return e.Resource + " not found" }

type AcademicYearService struct {
	repo *AcademicYearRepository
}

func NewAcademicYearService(repo *AcademicYearRepository) *AcademicYearService {
	return &AcademicYearService{repo: repo}
}

func (s *AcademicYearService) List(ctx context.Context, tenantID string, filter AcademicYearListFilter) ([]AcademicYearRow, int, error) {
	total, err := s.repo.Count(ctx, tenantID, filter)
	if err != nil {
		return nil, 0, err
	}
	years, err := s.repo.List(ctx, tenantID, filter)
	if err != nil {
		return nil, 0, err
	}
	return years, total, nil
}

func (s *AcademicYearService) Create(ctx context.Context, tenantID string, input CreateAcademicYearInput) (CreatedAcademicYear, error) {
	input.Code = strings.TrimSpace(input.Code)
	input.Name = strings.TrimSpace(input.Name)

	fields := map[string]string{}
	if input.Code == "" {
		fields["code"] = "Code is required"
	}
	if input.Name == "" {
		fields["name"] = "Name is required"
	}
	if len(fields) > 0 {
		return CreatedAcademicYear{}, ValidationError{Fields: fields}
	}

	exists, err := s.repo.CodeExists(ctx, tenantID, input.Code)
	if err != nil {
		return CreatedAcademicYear{}, err
	}
	if exists {
		return CreatedAcademicYear{}, ValidationError{Fields: map[string]string{"code": "Code already in use"}}
	}

	return s.repo.Create(ctx, tenantID, input)
}

func (s *AcademicYearService) Update(ctx context.Context, tenantID, yearID string, input UpdateAcademicYearInput) error {
	exists, err := s.repo.Exists(ctx, tenantID, yearID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{Resource: "academic year"}
	}

	if input.Name != nil {
		if err := s.repo.UpdateName(ctx, yearID, *input.Name); err != nil {
			return err
		}
	}
	if input.StartsOn != nil {
		if err := s.repo.UpdateStartsOn(ctx, yearID, *input.StartsOn); err != nil {
			return err
		}
	}
	if input.EndsOn != nil {
		if err := s.repo.UpdateEndsOn(ctx, yearID, *input.EndsOn); err != nil {
			return err
		}
	}
	if input.Status != nil {
		if err := s.repo.UpdateStatus(ctx, yearID, *input.Status); err != nil {
			return err
		}
	}
	return nil
}

func (s *AcademicYearService) Archive(ctx context.Context, tenantID, yearID string) error {
	exists, err := s.repo.Exists(ctx, tenantID, yearID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{Resource: "academic year"}
	}
	return s.repo.Archive(ctx, yearID)
}
