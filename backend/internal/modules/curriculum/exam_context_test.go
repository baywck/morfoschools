package curriculum

import "testing"

func TestEnsureExamCurriculumContextNotApplicable(t *testing.T) {
	subjectID := "subject-1"
	got, err := EnsureExamCurriculumContext(nil, nil, nil, ExamCurriculumContextInput{
		SubjectID:    &subjectID,
		SubjectName:  "Matematika",
		SubjectCode:  "matematika",
		GradeLevel:   "4",
		UsesKisiKisi: false,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Status != "not_applicable" || got.Source != "none" {
		t.Fatalf("unexpected status/source: %+v", got)
	}
	if got.SubjectID == nil || *got.SubjectID != subjectID {
		t.Fatalf("expected subject id to round-trip, got %+v", got.SubjectID)
	}
	if len(got.Elements) != 0 {
		t.Fatalf("expected empty elements, got %+v", got.Elements)
	}
}

func TestEnsureExamCurriculumContextMissingRequiredExamInfo(t *testing.T) {
	got, err := EnsureExamCurriculumContext(nil, nil, nil, ExamCurriculumContextInput{UsesKisiKisi: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Status != "missing" {
		t.Fatalf("expected missing status, got %+v", got)
	}
	if len(got.Warnings) == 0 {
		t.Fatalf("expected warning, got %+v", got)
	}
}
