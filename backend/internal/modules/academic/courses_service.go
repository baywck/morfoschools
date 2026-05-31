package academic

import (
	"context"
	"strings"
)

type CourseService struct {
	repo *CourseRepository
}

func NewCourseService(repo *CourseRepository) *CourseService {
	return &CourseService{repo: repo}
}

func (s *CourseService) List(ctx context.Context, tenantID string, filter CourseListFilter) ([]CourseRow, int, error) {
	total, err := s.repo.Count(ctx, tenantID, filter)
	if err != nil {
		return nil, 0, err
	}
	courses, err := s.repo.List(ctx, tenantID, filter)
	if err != nil {
		return nil, 0, err
	}
	return courses, total, nil
}

func (s *CourseService) Create(ctx context.Context, tenantID string, input CreateCourseInput) (CreatedCourse, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.SubjectID = strings.TrimSpace(input.SubjectID)
	if input.Title == "" {
		return CreatedCourse{}, ValidationError{Fields: map[string]string{"title": "Title is required"}}
	}
	return s.repo.Create(ctx, tenantID, input)
}

func (s *CourseService) Update(ctx context.Context, tenantID, courseID string, input UpdateCourseInput) error {
	exists, err := s.repo.Exists(ctx, tenantID, courseID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{Resource: "course"}
	}

	if input.Title != nil {
		if err := s.repo.UpdateTitle(ctx, courseID, *input.Title); err != nil {
			return err
		}
	}
	if input.Description != nil {
		if err := s.repo.UpdateDescription(ctx, courseID, *input.Description); err != nil {
			return err
		}
	}
	return nil
}

func (s *CourseService) Publish(ctx context.Context, tenantID, courseID string) error {
	exists, err := s.repo.Exists(ctx, tenantID, courseID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{Resource: "course"}
	}
	return s.repo.Publish(ctx, courseID)
}

func (s *CourseService) Archive(ctx context.Context, tenantID, courseID string) error {
	exists, err := s.repo.Exists(ctx, tenantID, courseID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{Resource: "course"}
	}
	return s.repo.Archive(ctx, courseID)
}
