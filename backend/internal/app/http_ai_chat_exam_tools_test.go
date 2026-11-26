package app

import (
	"context"
	"strings"
	"testing"

	chatagent "morfoschools/backend/internal/agents/chat"
)

type fakeExamStore struct {
	matches   []examMatch
	subjectID string
	subjectOK bool
	// subjectUnassigned: subject exists but the teacher lacks the assignment.
	subjectUnassigned bool
	createdID         string
	lastCreate        createExamInput
	findCalled        bool
	findArgs          [3]string // subject, grade, title
	targetSetTo       string
	targetCalled      bool
}

func (f *fakeExamStore) FindExams(_ context.Context, _ /*tenantID*/, _ /*userID*/, subject, gradeLevel, title string, _ int) ([]examMatch, error) {
	f.findCalled = true
	f.findArgs = [3]string{subject, gradeLevel, title}
	return f.matches, nil
}

func (f *fakeExamStore) ResolveSubjectID(_ context.Context, _ /*tenantID*/, name string) (string, string, bool, error) {
	if f.subjectOK {
		return f.subjectID, name, true, nil
	}
	return "", "", false, nil
}

func (f *fakeExamStore) SubjectAllowed(context.Context, string, string, string) bool {
	return !f.subjectUnassigned
}

func (f *fakeExamStore) CreateExamWithBlueprint(_ context.Context, _ /*tenantID*/, _ /*userID*/ string, in createExamInput, _ chatagent.Request, _ chatagent.ToolCall) (string, error) {
	f.lastCreate = in
	return f.createdID, nil
}

func (f *fakeExamStore) SetSessionTarget(_ context.Context, _ /*sessionID*/, _ /*userID*/, examID string) error {
	f.targetCalled = true
	f.targetSetTo = examID
	return nil
}

func newExamRegistry(store examToolStore, canCreate bool) examToolRegistry {
	return examToolRegistry{store: store, tenantID: "tenant-1", userID: "user-1", canCreate: canCreate}
}

func TestFindExamsSingleMatchSetsTarget(t *testing.T) {
	store := &fakeExamStore{matches: []examMatch{
		{ID: "exam-9", Title: "UAS Pancasila", SubjectName: "Pendidikan Pancasila", GradeLevel: "11", Status: "draft", SlotCount: 12},
	}}
	reg := newExamRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: findExamsToolName, Arguments: `{"subject":"Pancasila","grade_level":"11"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !store.findCalled || store.findArgs[0] != "Pancasila" || store.findArgs[1] != "11" {
		t.Fatalf("find not called with expected args: %#v", store.findArgs)
	}
	// Exactly one match → becomes the session's active target.
	if !store.targetCalled || store.targetSetTo != "exam-9" {
		t.Fatalf("expected target set to exam-9, got called=%v to=%q", store.targetCalled, store.targetSetTo)
	}
	// Result must NOT leak the raw exam id for the model to transcribe.
	if strings.Contains(res.Content, "exam-9") {
		t.Fatalf("result should not expose the raw exam id:\n%s", res.Content)
	}
	for _, want := range []string{"UAS Pancasila", "target simpan aktif"} {
		if !strings.Contains(res.Content, want) {
			t.Fatalf("result missing %q:\n%s", want, res.Content)
		}
	}
}

func TestFindExamsMultiMatchDoesNotSetTarget(t *testing.T) {
	store := &fakeExamStore{matches: []examMatch{
		{ID: "e1", Title: "UAS Pancasila A", GradeLevel: "11", SlotCount: 5},
		{ID: "e2", Title: "UAS Pancasila B", GradeLevel: "11", SlotCount: 0},
	}}
	reg := newExamRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		Name: findExamsToolName, Arguments: `{"subject":"Pancasila"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.targetCalled {
		t.Fatal("multiple matches must not auto-set a target")
	}
	if !strings.Contains(res.Content, "title") {
		t.Fatalf("expected disambiguation guidance mentioning title, got:\n%s", res.Content)
	}
}

func TestFindExamsEmptySuggestsCreate(t *testing.T) {
	reg := newExamRegistry(&fakeExamStore{matches: nil}, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{}, chatagent.ToolCall{
		Name: findExamsToolName, Arguments: `{"subject":"Fisika","grade_level":"12"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Content, "create_exam") {
		t.Fatalf("expected create_exam suggestion, got: %s", res.Content)
	}
}

func TestCreateExamResolvesSubjectAndReturnsID(t *testing.T) {
	store := &fakeExamStore{subjectID: "subj-1", subjectOK: true, createdID: "exam-new"}
	reg := newExamRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{}, chatagent.ToolCall{
		ID: "c", Name: createExamToolName,
		Arguments: `{"title":"UAS Pancasila Kelas 11","subject":"Pendidikan Pancasila","grade_level":"11","exam_type":"uas"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.lastCreate.SubjectID != "subj-1" {
		t.Fatalf("subject not resolved into create input: %#v", store.lastCreate)
	}
	if store.lastCreate.ExamType != "final" {
		t.Fatalf("exam_type 'uas' should normalize to 'final', got %q", store.lastCreate.ExamType)
	}
	// New exam becomes the session target (not transcribed by the model), and
	// the result points to the next step without exposing the raw id.
	if store.targetSetTo != "exam-new" {
		t.Fatalf("expected new exam set as target, got %q", store.targetSetTo)
	}
	if !strings.Contains(res.Content, "create_blueprint_slots") {
		t.Fatalf("result should mention next step: %s", res.Content)
	}
}

func TestCreateExamUnassignedSubjectCreatesWithoutSubject(t *testing.T) {
	store := &fakeExamStore{subjectID: "subj-1", subjectOK: true, subjectUnassigned: true, createdID: "exam-y"}
	reg := newExamRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{}, chatagent.ToolCall{
		Name: createExamToolName, Arguments: `{"title":"Ujian Y","subject":"Matematika"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.lastCreate.SubjectID != "" {
		t.Fatalf("unassigned subject must not be linked (author couldn't manage the exam): %#v", store.lastCreate)
	}
	if !strings.Contains(res.Content, "tidak ditugaskan") {
		t.Fatalf("result should explain the skipped subject: %s", res.Content)
	}
}

func TestCreateExamUnknownSubjectStillCreates(t *testing.T) {
	store := &fakeExamStore{subjectOK: false, createdID: "exam-x"}
	reg := newExamRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{}, chatagent.ToolCall{
		Name: createExamToolName, Arguments: `{"title":"Ujian X","subject":"Mapel Antah"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.lastCreate.SubjectID != "" {
		t.Fatalf("unknown subject must not set a subject id: %#v", store.lastCreate)
	}
	if store.targetSetTo != "exam-x" {
		t.Fatalf("expected new exam set as target: %q", store.targetSetTo)
	}
	_ = res
}

func TestCreateExamRequiresTitle(t *testing.T) {
	reg := newExamRegistry(&fakeExamStore{}, true)
	if _, err := reg.Execute(context.Background(), chatagent.Request{}, chatagent.ToolCall{
		Name: createExamToolName, Arguments: `{"subject":"X"}`,
	}); err == nil {
		t.Fatal("expected error when title missing")
	}
}

func TestCreateExamHiddenWithoutPermission(t *testing.T) {
	reg := newExamRegistry(&fakeExamStore{}, false)
	specs := reg.Specs(chatagent.Request{})
	for _, s := range specs {
		if s.Name == createExamToolName {
			t.Fatal("create_exam must not be advertised without exams:write")
		}
	}
	// find_exams is always available.
	if len(specs) != 1 || specs[0].Name != findExamsToolName {
		t.Fatalf("expected only find_exams, got %#v", specs)
	}
	// Executing create_exam without permission must be refused.
	if _, err := reg.Execute(context.Background(), chatagent.Request{}, chatagent.ToolCall{
		Name: createExamToolName, Arguments: `{"title":"X"}`,
	}); err == nil {
		t.Fatal("expected permission error")
	}
}

func TestNormalizeExamType(t *testing.T) {
	cases := map[string]string{
		"uas": "final", "pas": "final", "uts": "midterm", "pts": "midterm",
		"quiz": "quiz", "final": "final", "": "final", "aneh": "final",
	}
	for in, want := range cases {
		if got := normalizeExamType(in); got != want {
			t.Fatalf("normalizeExamType(%q)=%q want %q", in, got, want)
		}
	}
}
