package app

import (
	"context"
	"strings"
	"testing"

	chatagent "morfoschools/backend/internal/agents/chat"
	programsmodule "morfoschools/backend/internal/modules/programs"
	"morfoschools/backend/internal/platform/aiaudit"
)

type fakeProgramStore struct {
	matches       []programMatch
	status        string
	owner         string
	sections      []programsmodule.ProgramSectionRow
	gradeFields   map[string]string
	resolutions   map[string]itemResolution // key itemType+"|"+title
	createdID     string
	sessionTarget string
	targetSetTo   string

	createCalled     bool
	sectionsCalled   bool
	itemsCalled      bool
	lastItems        []programsmodule.AIItemCreate
	lastSections     []programsmodule.AISectionCreate
	deletedSectionID string
	lastKind         string
}

func (f *fakeProgramStore) FindPrograms(context.Context, string, string, string, string, int) ([]programMatch, error) {
	return f.matches, nil
}

func (f *fakeProgramStore) ProgramStatusOwner(context.Context, string, string) (string, string, error) {
	return f.status, f.owner, nil
}

func (f *fakeProgramStore) ProgramStructure(context.Context, string, string) ([]programsmodule.ProgramSectionRow, error) {
	return f.sections, nil
}

func (f *fakeProgramStore) ValidateGradeLevel(context.Context, string, string) map[string]string {
	return f.gradeFields
}

func (f *fakeProgramStore) CreateProgram(_ context.Context, in programsmodule.AICreateProgramInput) (string, error) {
	f.createCalled = true
	f.lastKind = in.Kind
	return f.createdID, nil
}

func (f *fakeProgramStore) CreateSections(_ context.Context, _, _, _ string, secs []programsmodule.AISectionCreate, _ aiaudit.Audit) (int, error) {
	f.sectionsCalled = true
	f.lastSections = secs
	return len(secs), nil
}

func (f *fakeProgramStore) DeleteSection(_ context.Context, _, _, _, sectionID string, _ aiaudit.Audit) error {
	f.deletedSectionID = sectionID
	return nil
}

func (f *fakeProgramStore) AddItems(_ context.Context, _, _, _ string, items []programsmodule.AIItemCreate, _ aiaudit.Audit) (int, error) {
	f.itemsCalled = true
	f.lastItems = items
	return len(items), nil
}

func (f *fakeProgramStore) ResolveItemByTitle(_ context.Context, _ string, itemType, title string) (itemResolution, error) {
	if f.resolutions == nil {
		return itemResolution{}, nil
	}
	return f.resolutions[itemType+"|"+title], nil
}

func (f *fakeProgramStore) SetSessionTargetProgram(_ context.Context, _, _, programID string) error {
	f.targetSetTo = programID
	return nil
}

func (f *fakeProgramStore) LoadSessionTargetProgram(context.Context, string, string) (string, error) {
	return f.sessionTarget, nil
}

func newProgramRegistry(store programToolStore, canWrite bool) programToolRegistry {
	return programToolRegistry{store: store, tenantID: "tenant-1", userID: "user-1", canWrite: canWrite}
}

func sampleSections() []programsmodule.ProgramSectionRow {
	return []programsmodule.ProgramSectionRow{
		{ID: "sec-1", Title: "Tahap 1", UnlockMode: "sequential"},
	}
}

func TestProgramSpecsHideMutationsWithoutPermission(t *testing.T) {
	reg := newProgramRegistry(&fakeProgramStore{}, false)
	for _, spec := range reg.Specs(chatagent.Request{}) {
		if spec.Mutating {
			t.Fatalf("mutating tool %q advertised without programs:write", spec.Name)
		}
	}
}

func TestCreateProgramNormalizesKindAndRejectsBadGrade(t *testing.T) {
	store := &fakeProgramStore{createdID: "prog-1"}
	reg := newProgramRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: createProgramToolName, Arguments: `{"title":"Paket Semester 1","kind":"pengayaan"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome == "rejected" {
		t.Fatalf("unexpected rejection: %s", res.Content)
	}
	if store.lastKind != "enrichment" {
		t.Fatalf("expected kind normalized to enrichment, got %q", store.lastKind)
	}
	if store.targetSetTo != "prog-1" {
		t.Fatalf("expected target prog-1, got %q", store.targetSetTo)
	}
	if !strings.Contains(res.Content, "BERHASIL") || !strings.Contains(res.Content, "/app/programs/prog-1") {
		t.Fatalf("expected BERHASIL + link, got: %s", res.Content)
	}

	store = &fakeProgramStore{gradeFields: map[string]string{"gradeLevel": "Grade level is outside this tenant's enabled phases"}}
	reg = newProgramRegistry(store, true)
	res, err = reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: createProgramToolName, Arguments: `{"title":"P","grade_level":"3"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "enabled phases") {
		t.Fatalf("expected grade rejection quoting message, got: %s", res.Content)
	}
	if store.createCalled {
		t.Fatal("store must not create program with invalid grade")
	}
}

func TestAddItemsResolvesTitlesAndDefaultsRequired(t *testing.T) {
	store := &fakeProgramStore{
		status: "draft", owner: "user-1", sessionTarget: "prog-1", sections: sampleSections(),
		resolutions: map[string]itemResolution{
			"course|Aljabar Dasar": {ID: "course-1", Title: "Aljabar Dasar", Status: "published"},
			"exam|UAS Matematika":  {ID: "exam-1", Title: "UAS Matematika", Status: "draft"},
		},
	}
	reg := newProgramRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: addProgramItemsToolName,
		Arguments: `{"items":[
			{"section_position":1,"item_type":"course","title":"Aljabar Dasar"},
			{"section_position":1,"item_type":"exam","title":"UAS Matematika","is_required":false}
		]}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome == "rejected" {
		t.Fatalf("unexpected rejection: %s", res.Content)
	}
	if !store.itemsCalled || len(store.lastItems) != 2 {
		t.Fatalf("expected 2 items stored, got %#v", store.lastItems)
	}
	if store.lastItems[0].ItemID != "course-1" || !store.lastItems[0].IsRequired {
		t.Fatalf("first item should be required course-1: %#v", store.lastItems[0])
	}
	if store.lastItems[1].ItemID != "exam-1" || store.lastItems[1].IsRequired {
		t.Fatalf("second item should be optional exam-1: %#v", store.lastItems[1])
	}
	if store.lastItems[0].SectionID != "sec-1" {
		t.Fatalf("section position should resolve to sec-1: %#v", store.lastItems[0])
	}
}

func TestAddItemsRejectsAmbiguousAndMissingTitlesListingCandidates(t *testing.T) {
	store := &fakeProgramStore{
		status: "draft", owner: "user-1", sessionTarget: "prog-1", sections: sampleSections(),
		resolutions: map[string]itemResolution{
			"course|Aljabar": {Candidates: []string{`"Aljabar Dasar" (published)`, `"Aljabar Lanjut" (draft)`}},
		},
	}
	reg := newProgramRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: addProgramItemsToolName,
		Arguments: `{"items":[
			{"section_position":1,"item_type":"course","title":"Aljabar"},
			{"section_position":1,"item_type":"exam","title":"Tidak Ada"}
		]}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" {
		t.Fatalf("expected rejection, got: %s", res.Content)
	}
	for _, want := range []string{"Aljabar Dasar", "Aljabar Lanjut", "tidak ada exam", "judul lengkap persis"} {
		if !strings.Contains(res.Content, want) {
			t.Fatalf("rejection missing %q:\n%s", want, res.Content)
		}
	}
	if store.itemsCalled {
		t.Fatal("store must not be called when any title is unresolved")
	}
}

func TestProgramMutationsRejectedForNonOwnerOrNonDraft(t *testing.T) {
	store := &fakeProgramStore{status: "draft", owner: "someone-else", sessionTarget: "prog-1"}
	reg := newProgramRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: createProgramSectionsToolName, Arguments: `{"sections":[{"title":"T","unlock_mode":"sequential"}]}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "pemilik") {
		t.Fatalf("expected ownership rejection, got: %s", res.Content)
	}

	store = &fakeProgramStore{status: "published", owner: "user-1", sessionTarget: "prog-1"}
	reg = newProgramRegistry(store, true)
	res, err = reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: createProgramSectionsToolName, Arguments: `{"sections":[{"title":"T","unlock_mode":"always_open"}]}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "terkunci") {
		t.Fatalf("expected non-draft rejection, got: %s", res.Content)
	}
	if store.sectionsCalled {
		t.Fatal("store must not be called for non-draft program")
	}
}

func TestCreateSectionsValidatesUnlockMode(t *testing.T) {
	store := &fakeProgramStore{status: "draft", owner: "user-1", sessionTarget: "prog-1"}
	reg := newProgramRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: createProgramSectionsToolName, Arguments: `{"sections":[{"title":"T","unlock_mode":"bebas"}]}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "unlock_mode") {
		t.Fatalf("expected unlock_mode rejection, got: %s", res.Content)
	}
	if store.sectionsCalled {
		t.Fatal("store must not be called on invalid unlock_mode")
	}
}

// The duplication bug in the wild: a turn created sections 1-4, died, and the
// follow-up turn recreated all four. The skill only TELLS the model to read
// the structure first, so the guard has to live in the tool.
func TestCreateSectionsSkipsTitlesThatAlreadyExist(t *testing.T) {
	store := &fakeProgramStore{
		status: "draft", owner: "user-1", sessionTarget: "prog-1",
		sections: []programsmodule.ProgramSectionRow{
			{ID: "sec-1", Title: "Tahap 1", UnlockMode: "sequential"},
			{ID: "sec-2", Title: "Tahap 2", UnlockMode: "sequential"},
		},
	}
	reg := newProgramRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: createProgramSectionsToolName,
		// "  tahap 1 " differs only in case and spacing; "Tahap 3" is genuinely new.
		Arguments: `{"sections":[{"title":"  tahap 1 ","unlock_mode":"sequential"},{"title":"Tahap 3","unlock_mode":"sequential"}]}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.lastSections) != 1 || store.lastSections[0].Title != "Tahap 3" {
		t.Fatalf("only the new section may be created, got: %+v", store.lastSections)
	}
	if !strings.Contains(res.Content, "sudah ada") {
		t.Fatalf("result must tell the model the duplicate was skipped, got: %s", res.Content)
	}
}

func TestCreateSectionsDedupesWithinOnePayload(t *testing.T) {
	store := &fakeProgramStore{status: "draft", owner: "user-1", sessionTarget: "prog-1"}
	reg := newProgramRegistry(store, true)
	if _, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: createProgramSectionsToolName,
		Arguments: `{"sections":[{"title":"Tahap 1","unlock_mode":"sequential"},{"title":"Tahap 1","unlock_mode":"always_open"}]}`,
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.lastSections) != 1 {
		t.Fatalf("repeated title in one payload must collapse to one, got: %+v", store.lastSections)
	}
}

func TestDeleteSectionRequiresMatchingTitle(t *testing.T) {
	store := &fakeProgramStore{
		status: "draft", owner: "user-1", sessionTarget: "prog-1",
		sections: []programsmodule.ProgramSectionRow{
			{ID: "sec-1", Title: "Tahap 1", UnlockMode: "sequential"},
			{ID: "sec-2", Title: "Tahap 2", UnlockMode: "sequential"},
		},
	}
	reg := newProgramRegistry(store, true)

	// Position points at "Tahap 2" but the model confirmed "Tahap 1" — the
	// structure shifted under it, so nothing may be deleted.
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: deleteProgramSectionToolName, Arguments: `{"section_position":2,"confirm_title":"Tahap 1"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || store.deletedSectionID != "" {
		t.Fatalf("mismatched title must delete nothing, got outcome=%q deleted=%q", res.Outcome, store.deletedSectionID)
	}

	// Out of range is equally harmless.
	if _, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: deleteProgramSectionToolName, Arguments: `{"section_position":9,"confirm_title":"Tahap 2"}`,
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.deletedSectionID != "" {
		t.Fatal("out-of-range position must delete nothing")
	}

	// Matching position and title resolves to that section's id.
	if _, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: deleteProgramSectionToolName, Arguments: `{"section_position":2,"confirm_title":"tahap 2"}`,
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.deletedSectionID != "sec-2" {
		t.Fatalf("expected sec-2 deleted, got %q", store.deletedSectionID)
	}
}
