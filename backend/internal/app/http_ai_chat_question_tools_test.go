package app

import (
	"context"
	"strings"
	"testing"

	chatagent "morfoschools/backend/internal/agents/chat"
	collabdomain "morfoschools/backend/internal/domain/collaboration"
	questionsdomain "morfoschools/backend/internal/domain/questions"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	examsmodule "morfoschools/backend/internal/modules/exams"
)

func hashOf(content string) string { return questionsdomain.HashContent(content) }

type fakeQuestionStore struct {
	status     string
	items      []examsmodule.AIQuestionItem
	written    []examsmodule.AIQuestionWrite
	created    []examsmodule.AIQuestionCreate
	groupedIDs []string
	stim       examsmodule.AIStimulus
	absorbed   int
	target     string
}

func (f *fakeQuestionStore) ExamStatus(context.Context, string, string) (string, error) {
	if f.status == "" {
		return "draft", nil
	}
	return f.status, nil
}
func (f *fakeQuestionStore) ListItems(context.Context, string, string) ([]examsmodule.AIQuestionItem, error) {
	return f.items, nil
}
func (f *fakeQuestionStore) WriteQuestions(_ context.Context, _ string, writes []examsmodule.AIQuestionWrite, _ blueprintsmodule.AIAudit) error {
	f.written = append(f.written, writes...)
	return nil
}
func (f *fakeQuestionStore) CreateQuestions(_ context.Context, _ string, creates []examsmodule.AIQuestionCreate, _ blueprintsmodule.AIAudit) (int, error) {
	f.created = append(f.created, creates...)
	return len(creates), nil
}
func (f *fakeQuestionStore) GroupQuestions(_ context.Context, _ string, ids []string, stim examsmodule.AIStimulus, _ blueprintsmodule.AIAudit) (string, int, error) {
	f.groupedIDs = ids
	f.stim = stim
	return "group-1", f.absorbed, nil
}
func (f *fakeQuestionStore) SessionTargetExam(context.Context, string, string) (string, error) {
	return f.target, nil
}

func newQuestionRegistry(store questionStore) questionToolRegistry {
	return questionToolRegistry{
		store:    store,
		tenantID: "tenant-1",
		userID:   "user-1",
		resolveAccess: func(context.Context, string) (collabdomain.ResourceAccess, error) {
			return fullAccess(), nil
		},
	}
}

func specOnlyMC(id string) examsmodule.AIQuestionItem {
	return examsmodule.AIQuestionItem{ID: id, QuestionType: "multiple_choice", CognitiveLevel: "C3", IndikatorSoal: "Disajikan tabel, peserta didik dapat menghitung"}
}

const validMCWrite = `{"items":[{"position":1,"content":"Berapakah 2+2?","options":[{"content":"3"},{"content":"4","is_correct":true},{"content":"5"},{"content":"6"}]}]}`

func TestWriteQuestionsFillsSpecOnlyRow(t *testing.T) {
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{specOnlyMC("q-1")}}
	reg := newQuestionRegistry(store)
	res, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: writeQuestionsToolName, Arguments: validMCWrite})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(res.Content, "BERHASIL:") {
		t.Fatalf("expected BERHASIL, got %q", res.Content)
	}
	if len(store.written) != 1 || store.written[0].QuestionID != "q-1" {
		t.Fatalf("expected write to q-1, got %+v", store.written)
	}
	if len(store.written[0].Options) != 4 || !store.written[0].Options[1].IsCorrect {
		t.Fatalf("options not mapped: %+v", store.written[0].Options)
	}
}

func TestWriteQuestionsRejectsOverwriteWithoutFlag(t *testing.T) {
	filled := specOnlyMC("q-1")
	filled.Content = "Soal lama"
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{filled}}
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: writeQuestionsToolName, Arguments: validMCWrite})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "overwrite") {
		t.Fatalf("expected overwrite rejection, got %q (%s)", res.Content, res.Outcome)
	}
	if len(store.written) != 0 {
		t.Fatal("nothing should be written")
	}
}

func TestWriteQuestionsRejectsInvalidPayloadForRowType(t *testing.T) {
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{specOnlyMC("q-1")}}
	args := `{"items":[{"position":1,"content":"Berapakah 2+2?","options":[{"content":"4","is_correct":true}]}]}`
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: writeQuestionsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "Pilihan Ganda") {
		t.Fatalf("expected type-validation rejection, got %q", res.Content)
	}
}

func TestWriteQuestionsRejectsNonDraftExam(t *testing.T) {
	store := &fakeQuestionStore{status: "published", items: []examsmodule.AIQuestionItem{specOnlyMC("q-1")}}
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: writeQuestionsToolName, Arguments: validMCWrite})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "published") {
		t.Fatalf("expected non-draft rejection, got %q", res.Content)
	}
}

func TestWriteQuestionsRejectsUnknownPosition(t *testing.T) {
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{specOnlyMC("q-1")}}
	args := `{"items":[{"position":5,"content":"X?","options":[{"content":"a","is_correct":true},{"content":"b"}]}]}`
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: writeQuestionsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "nomor 5") {
		t.Fatalf("expected unknown-position rejection, got %q", res.Content)
	}
}

func TestWriteQuestionsRejectsShortAnswerWithoutKey(t *testing.T) {
	item := specOnlyMC("q-1")
	item.QuestionType = "short_answer"
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{item}}
	args := `{"items":[{"position":1,"content":"Ibukota Indonesia adalah ..."}]}`
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: writeQuestionsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "correct_answer") {
		t.Fatalf("expected missing-key rejection, got %q", res.Content)
	}
}

func TestWriteQuestionsRejectsDuplicateContentInBatch(t *testing.T) {
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{specOnlyMC("q-1"), specOnlyMC("q-2")}}
	args := `{"items":[
		{"position":1,"content":"Berapakah 2+2?","options":[{"content":"4","is_correct":true},{"content":"5"}]},
		{"position":2,"content":"Berapakah 2+2?","options":[{"content":"4","is_correct":true},{"content":"5"}]}]}`
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: writeQuestionsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "identik") {
		t.Fatalf("expected duplicate rejection, got %q", res.Content)
	}
}

func TestGetQuestionsFormatsOrdinalsAndStatus(t *testing.T) {
	filled := specOnlyMC("q-2")
	filled.Content = "Berapakah 2+2?"
	filled.Options = []examsmodule.AIItemOption{{Content: "3"}, {Content: "4", IsCorrect: true}}
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{specOnlyMC("q-1"), filled}}
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: getQuestionsToolName, Arguments: `{}`})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"Nomor 1", "(belum diisi)", "Nomor 2", "Opsi B. 4 ✔", "Status konten: lengkap"} {
		if !strings.Contains(res.Content, want) {
			t.Fatalf("expected %q in output, got:\n%s", want, res.Content)
		}
	}
}

func TestCreateQuestionsAppendsContentOnlyRows(t *testing.T) {
	store := &fakeQuestionStore{}
	args := `{"items":[
		{"question_type":"Pilihan Ganda","content":"Berapakah 2+2?","options":[{"content":"3"},{"content":"4","is_correct":true}]},
		{"question_type":"Uraian","content":"Jelaskan proses fotosintesis.","explanation":"Pedoman: cahaya (5), klorofil (5)"}]}`
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: createQuestionsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(res.Content, "BERHASIL:") {
		t.Fatalf("expected BERHASIL, got %q", res.Content)
	}
	if len(store.created) != 2 {
		t.Fatalf("expected 2 creates, got %d", len(store.created))
	}
	if store.created[0].QuestionType != "multiple_choice" || store.created[0].Points != 5 {
		t.Fatalf("PG defaults wrong: %+v", store.created[0])
	}
	if store.created[1].QuestionType != "essay" || store.created[1].Points != 10 {
		t.Fatalf("essay defaults wrong: %+v", store.created[1])
	}
}

func TestCreateQuestionsRejectsUnknownType(t *testing.T) {
	store := &fakeQuestionStore{}
	args := `{"items":[{"question_type":"Menjodohkan","content":"X?"}]}`
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: createQuestionsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "tidak dikenal") {
		t.Fatalf("expected unknown-type rejection, got %q", res.Content)
	}
}

func TestCreateQuestionsRejectsDuplicateOfExistingRow(t *testing.T) {
	existing := specOnlyMC("q-1")
	existing.Content = "Berapakah 2+2?"
	existing.ContentHash = hashOf("Berapakah 2+2?")
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{existing}}
	args := `{"items":[{"question_type":"Pilihan Ganda","content":"Berapakah 2+2?","options":[{"content":"3"},{"content":"4","is_correct":true}]}]}`
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: createQuestionsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "identik") {
		t.Fatalf("expected duplicate rejection, got %q", res.Content)
	}
}

func TestGroupQuestionsGroupsUngroupedSameSectionRows(t *testing.T) {
	a, b := specOnlyMC("q-1"), specOnlyMC("q-2")
	a.SectionID, b.SectionID = "sec-1", "sec-1"
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{a, b}}
	args := `{"positions":[1,2],"stimulus_title":"Teks Anekdot","stimulus_content":"Pada suatu hari ..."}`
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: groupQuestionsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(res.Content, "BERHASIL:") {
		t.Fatalf("expected BERHASIL, got %q", res.Content)
	}
	if len(store.groupedIDs) != 2 || store.groupedIDs[0] != "q-1" || store.stim.Title != "Teks Anekdot" {
		t.Fatalf("group call not mapped: ids=%v stim=%+v", store.groupedIDs, store.stim)
	}
}

func TestGroupQuestionsRejectsAlreadyGroupedRow(t *testing.T) {
	a, b := specOnlyMC("q-1"), specOnlyMC("q-2")
	b.GroupID, b.GroupTitle = "g-9", "Teks Lama"
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{a, b}}
	args := `{"positions":[1,2],"stimulus_title":"T","stimulus_content":"C"}`
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: groupQuestionsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "sudah tergabung") {
		t.Fatalf("expected already-grouped rejection, got %q", res.Content)
	}
}

func TestGroupQuestionsAbsorbsPerItemStimulus(t *testing.T) {
	// A member carrying its own stimulus must NOT deadlock the group (the model
	// has no tool to detach it); the group stimulus takes over and the result
	// reports how many were replaced.
	a, b := specOnlyMC("q-1"), specOnlyMC("q-2")
	b.StimulusID, b.StimulusTitle = "st-1", "Tabungan Andi"
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{a, b}, absorbed: 1}
	args := `{"positions":[1,2],"stimulus_title":"T","stimulus_content":"C"}`
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: groupQuestionsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(res.Content, "BERHASIL:") {
		t.Fatalf("expected success, got %q", res.Content)
	}
	if len(store.groupedIDs) != 2 {
		t.Fatalf("both rows should be grouped: %v", store.groupedIDs)
	}
	if !strings.Contains(res.Content, "1 stimulus per-soal digantikan") {
		t.Fatalf("result should report absorbed stimuli: %q", res.Content)
	}
}

func TestGroupQuestionsRejectsMixedSections(t *testing.T) {
	a, b := specOnlyMC("q-1"), specOnlyMC("q-2")
	a.SectionID, b.SectionID = "sec-1", "sec-2"
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{a, b}}
	args := `{"positions":[1,2],"stimulus_title":"T","stimulus_content":"C"}`
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: groupQuestionsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "section berbeda") {
		t.Fatalf("expected mixed-section rejection, got %q", res.Content)
	}
}

func TestGroupQuestionsRequiresTwoMembers(t *testing.T) {
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{specOnlyMC("q-1")}}
	args := `{"positions":[1],"stimulus_title":"T","stimulus_content":"C"}`
	if _, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: groupQuestionsToolName, Arguments: args}); err == nil {
		t.Fatal("expected error for single-member group")
	}
}

func TestWriteQuestionsAttachesPerItemStimulus(t *testing.T) {
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{specOnlyMC("q-1")}}
	args := `{"items":[{"position":1,"content":"Berdasarkan teks, berapa hasil akhirnya?","options":[{"content":"4","is_correct":true},{"content":"5"}],"stimulus":{"title":"Tabungan Andi","content":"Andi menabung ..."}}]}`
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: writeQuestionsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(res.Content, "BERHASIL:") {
		t.Fatalf("expected BERHASIL, got %q", res.Content)
	}
	if len(store.written) != 1 || store.written[0].Stimulus == nil || store.written[0].Stimulus.Title != "Tabungan Andi" {
		t.Fatalf("stimulus not mapped: %+v", store.written)
	}
}

func TestWriteQuestionsRejectsStimulusOnGroupedRow(t *testing.T) {
	row := specOnlyMC("q-1")
	row.GroupID, row.GroupTitle = "g-1", "Teks Grup"
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{row}}
	args := `{"items":[{"position":1,"content":"X?","options":[{"content":"a","is_correct":true},{"content":"b"}],"stimulus":{"title":"T","content":"C"}}]}`
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: writeQuestionsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "grup") {
		t.Fatalf("expected group-XOR-stimulus rejection, got %q", res.Content)
	}
}

func TestGetQuestionsShowsPerItemStimulus(t *testing.T) {
	row := specOnlyMC("q-1")
	row.StimulusID, row.StimulusTitle = "st-1", "Tabungan Andi"
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{row}}
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: getQuestionsToolName, Arguments: `{}`})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Content, "Stimulus: «Tabungan Andi»") {
		t.Fatalf("expected stimulus label, got:\n%s", res.Content)
	}
}

func TestGetQuestionsShowsGroupMembership(t *testing.T) {
	a := specOnlyMC("q-1")
	a.GroupID, a.GroupTitle = "g-1", "Teks Anekdot"
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{a}}
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: getQuestionsToolName, Arguments: `{}`})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Content, "Grup: «Teks Anekdot»") {
		t.Fatalf("expected group label, got:\n%s", res.Content)
	}
}

func TestGetQuestionsFiltersPositions(t *testing.T) {
	store := &fakeQuestionStore{items: []examsmodule.AIQuestionItem{specOnlyMC("q-1"), specOnlyMC("q-2"), specOnlyMC("q-3")}}
	res, err := newQuestionRegistry(store).Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c1", Name: getQuestionsToolName, Arguments: `{"positions":[2]}`})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Content, "Nomor 2") || strings.Contains(res.Content, "Nomor 3") {
		t.Fatalf("expected only Nomor 2, got:\n%s", res.Content)
	}
}
