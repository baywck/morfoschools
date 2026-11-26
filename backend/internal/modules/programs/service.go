package programs

import (
	"context"
	"strings"
)

type ProgramService struct {
	repo *ProgramRepository
}

func NewProgramService(repo *ProgramRepository) *ProgramService {
	return &ProgramService{repo: repo}
}

func (s *ProgramService) List(ctx context.Context, tenantID string, filter ProgramListFilter) ([]ProgramRow, int, error) {
	total, err := s.repo.Count(ctx, tenantID, filter)
	if err != nil {
		return nil, 0, err
	}
	programs, err := s.repo.List(ctx, tenantID, filter)
	if err != nil {
		return nil, 0, err
	}
	return programs, total, nil
}

func (s *ProgramService) Create(ctx context.Context, tenantID string, input CreateProgramInput) (CreatedProgram, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.GradeLevel = strings.TrimSpace(input.GradeLevel)
	input.SubjectID = strings.TrimSpace(input.SubjectID)
	if input.Kind == "" {
		input.Kind = "regular"
	}
	if input.Kind != "regular" && input.Kind != "remedial" && input.Kind != "enrichment" && input.Kind != "tryout" {
		return CreatedProgram{}, ValidationError{Fields: map[string]string{"kind": "Invalid program kind"}}
	}
	if input.Title == "" {
		return CreatedProgram{}, ValidationError{Fields: map[string]string{"title": "Title is required"}}
	}
	return s.repo.Create(ctx, tenantID, input)
}

func (s *ProgramService) Update(ctx context.Context, tenantID, programID string, input UpdateProgramInput) error {
	exists, err := s.repo.Exists(ctx, tenantID, programID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{Resource: "program"}
	}
	if input.Title != nil {
		if err := s.repo.UpdateTitle(ctx, programID, *input.Title); err != nil {
			return err
		}
	}
	if input.Description != nil {
		if err := s.repo.UpdateDescription(ctx, programID, *input.Description); err != nil {
			return err
		}
	}
	if input.Kind != nil {
		if err := s.repo.UpdateKind(ctx, programID, *input.Kind); err != nil {
			return err
		}
	}
	if input.GradeLevel != nil {
		if err := s.repo.UpdateGradeLevel(ctx, programID, *input.GradeLevel); err != nil {
			return err
		}
	}
	return nil
}

func (s *ProgramService) Publish(ctx context.Context, tenantID, programID string) error {
	exists, err := s.repo.Exists(ctx, tenantID, programID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{Resource: "program"}
	}
	return s.repo.Publish(ctx, programID)
}

// Unpublish reopens a published program for editing. Students lose access
// while it is draft — the reachable* gates require a published program — but
// nothing is destroyed, so republishing puts everyone back where they were.
func (s *ProgramService) Unpublish(ctx context.Context, tenantID, programID string) error {
	exists, err := s.repo.Exists(ctx, tenantID, programID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{Resource: "program"}
	}
	unpublished, err := s.repo.Unpublish(ctx, programID)
	if err != nil {
		return err
	}
	if !unpublished {
		return ConflictError{Message: "Program is not published"}
	}
	return nil
}

func (s *ProgramService) Archive(ctx context.Context, tenantID, programID string) error {
	exists, err := s.repo.Exists(ctx, tenantID, programID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{Resource: "program"}
	}
	return s.repo.Archive(ctx, programID)
}
