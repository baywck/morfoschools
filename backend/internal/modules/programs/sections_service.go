package programs

import (
	"context"
	"strings"
)

func (s *ProgramService) ListSections(ctx context.Context, tenantID, programID string) ([]ProgramSectionRow, error) {
	sections, err := s.repo.ListSections(ctx, tenantID, programID)
	if err != nil {
		return nil, err
	}
	if sections == nil {
		sections = []ProgramSectionRow{}
	}
	return sections, nil
}

func (s *ProgramService) CreateSection(ctx context.Context, tenantID, programID string, input CreateProgramSectionInput) (CreatedProgramSection, error) {
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" {
		return CreatedProgramSection{}, ValidationError{Fields: map[string]string{"title": "Title is required"}}
	}
	if input.UnlockMode == "" {
		input.UnlockMode = "sequential"
	}
	if input.UnlockMode != "sequential" && input.UnlockMode != "always_open" {
		return CreatedProgramSection{}, ValidationError{Fields: map[string]string{"unlockMode": "Must be sequential or always_open"}}
	}
	sortOrder, err := s.repo.NextSectionSortOrder(ctx, programID)
	if err != nil {
		return CreatedProgramSection{}, err
	}
	sectionID, err := s.repo.CreateSection(ctx, tenantID, programID, input, sortOrder)
	if err != nil {
		return CreatedProgramSection{}, err
	}
	return CreatedProgramSection{ID: sectionID, Title: input.Title, SortOrder: sortOrder}, nil
}

func (s *ProgramService) UpdateSection(ctx context.Context, tenantID, sectionID string, input UpdateProgramSectionInput) error {
	return s.repo.UpdateSection(ctx, tenantID, sectionID, input)
}

func (s *ProgramService) DeleteSection(ctx context.Context, tenantID, sectionID string) error {
	return s.repo.DeleteSection(ctx, tenantID, sectionID)
}
