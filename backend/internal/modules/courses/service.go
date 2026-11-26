package courses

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
	input.GradeLevel = strings.TrimSpace(input.GradeLevel)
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
		if strings.TrimSpace(*input.Title) == "" {
			return ValidationError{Fields: map[string]string{"title": "Title is required"}}
		}
		if err := s.repo.UpdateTitle(ctx, tenantID, courseID, *input.Title); err != nil {
			return err
		}
	}
	if input.Description != nil {
		if err := s.repo.UpdateDescription(ctx, tenantID, courseID, *input.Description); err != nil {
			return err
		}
	}
	if input.GradeLevel != nil {
		if err := s.repo.UpdateGradeLevel(ctx, tenantID, courseID, *input.GradeLevel); err != nil {
			return err
		}
	}
	return nil
}

func (s *CourseService) Publish(ctx context.Context, tenantID, courseID string) error {
	status, fields, err := coursePublishValidation(ctx, s.repo.db, tenantID, courseID)
	if err != nil {
		return err
	}
	if status == "" {
		return NotFoundError{Resource: "course"}
	}
	if status != "draft" {
		return ConflictError{Message: "Course is not in draft status"}
	}
	if len(fields) > 0 {
		return ValidationError{Fields: fields}
	}
	published, err := s.repo.Publish(ctx, tenantID, courseID)
	if err != nil {
		return err
	}
	if !published {
		return ConflictError{Message: "Course is not in draft status"}
	}
	// A draft cycle may have deleted lessons; grant completions to students
	// whose progress now covers everything, or they stay stuck at 100%.
	return reconcileCourseCompletions(ctx, s.repo.db, tenantID, courseID)
}

// Unpublish returns a course to draft so its structure can be edited again.
//
// Allowed even while a published program references it. Programs are now
// published with draft items by design, and a draft item is simply not
// reachable: students stop seeing this course, it stops gating sequential
// sections, and it stops holding enrollments open (ItemIsLiveCondition).
// Completions already earned stay in program_item_progress, so republishing
// restores the previous state rather than resetting anyone.
func (s *CourseService) Unpublish(ctx context.Context, tenantID, courseID string) error {
	exists, err := s.repo.Exists(ctx, tenantID, courseID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{Resource: "course"}
	}
	unpublished, err := s.repo.Unpublish(ctx, tenantID, courseID)
	if err != nil {
		return err
	}
	if !unpublished {
		return ConflictError{Message: "Course is not published"}
	}
	return nil
}

func (s *CourseService) Archive(ctx context.Context, tenantID, courseID string) error {
	exists, err := s.repo.Exists(ctx, tenantID, courseID)
	if err != nil {
		return err
	}
	if !exists {
		return NotFoundError{Resource: "course"}
	}
	referenced, err := s.repo.ReferencedByPublishedProgram(ctx, tenantID, courseID)
	if err != nil {
		return err
	}
	if referenced {
		return ConflictError{Message: "Course is part of a published program; archive the program first"}
	}
	archived, err := s.repo.Archive(ctx, tenantID, courseID)
	if err != nil {
		return err
	}
	if !archived {
		return ConflictError{Message: "Course is already archived"}
	}
	return nil
}
