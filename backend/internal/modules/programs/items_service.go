package programs

import (
	"context"
	"strings"
)

func (s *ProgramService) CreateItem(ctx context.Context, tenantID, sectionID string, input CreateProgramItemInput) (CreatedProgramItem, error) {
	fields := map[string]string{}
	if input.ItemType != "course" && input.ItemType != "exam" {
		fields["itemType"] = "Must be 'course' or 'exam'"
	}
	input.ItemID = strings.TrimSpace(input.ItemID)
	if input.ItemID == "" {
		fields["itemId"] = "Item ID is required"
	}
	if len(fields) > 0 {
		return CreatedProgramItem{}, ValidationError{Fields: fields}
	}

	programID, err := s.repo.ProgramIDForSection(ctx, tenantID, sectionID)
	if err != nil {
		return CreatedProgramItem{}, NotFoundError{Resource: "section"}
	}
	isRequired := true
	if input.IsRequired != nil {
		isRequired = *input.IsRequired
	}
	maxAttempts := 1
	if input.MaxAttempts != nil {
		maxAttempts = *input.MaxAttempts
	}
	sortOrder, err := s.repo.NextItemSortOrder(ctx, sectionID)
	if err != nil {
		return CreatedProgramItem{}, err
	}
	itemID, err := s.repo.CreateItem(ctx, tenantID, programID, sectionID, input, sortOrder, isRequired, maxAttempts)
	if err != nil {
		return CreatedProgramItem{}, err
	}
	return CreatedProgramItem{ID: itemID, ItemType: input.ItemType, SortOrder: sortOrder}, nil
}

func (s *ProgramService) UpdateItem(ctx context.Context, tenantID, itemID string, input UpdateProgramItemInput) error {
	return s.repo.UpdateItem(ctx, tenantID, itemID, input)
}

func (s *ProgramService) DeleteItem(ctx context.Context, tenantID, itemID string) error {
	return s.repo.DeleteItem(ctx, tenantID, itemID)
}
