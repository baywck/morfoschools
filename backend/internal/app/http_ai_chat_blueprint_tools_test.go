package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	chatagent "morfoschools/backend/internal/agents/chat"
	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
	collabdomain "morfoschools/backend/internal/domain/collaboration"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

type fakeBlueprintStore struct {
	ref         blueprintsmodule.ExamBlueprintRef
	refErr      error
	ensureID    string
	slots       []blueprintsmodule.SlotRow
	posToID     map[int]string
	inserted    [][]blueprintsdomain.SlotPayload
	updated     []string
	updatedP    []blueprintsdomain.SlotPayload
	deleted     []string
	validate    func(blueprintsdomain.SlotPayload) map[string]string
	ensureErr   error
	ensureCalls int
	target      string
	cpElements  map[string]string
}

func (f *fakeBlueprintStore) ResolveBlueprint(context.Context, string) (blueprintsmodule.ExamBlueprintRef, error) {
	return f.ref, f.refErr
}
func (f *fakeBlueprintStore) EnsureBlueprint(context.Context, string, string) (string, error) {
	f.ensureCalls++
	return f.ensureID, f.ensureErr
}
func (f *fakeBlueprintStore) ListSlots(context.Context, string) ([]blueprintsmodule.SlotRow, error) {
	return f.slots, nil
}
func (f *fakeBlueprintStore) SlotIDByPosition(_ context.Context, _ string, pos int) (string, error) {
	id, ok := f.posToID[pos]
	if !ok {
		return "", errors.New("not found")
	}
	return id, nil
}
func (f *fakeBlueprintStore) BulkInsert(_ context.Context, _ string, slots []blueprintsdomain.SlotPayload, _ blueprintsmodule.AIAudit) (int, error) {
	f.inserted = append(f.inserted, slots)
	return len(slots), nil
}
func (f *fakeBlueprintStore) UpdateSlot(_ context.Context, slotID, _ string, p blueprintsdomain.SlotPayload, _ blueprintsmodule.AIAudit) error {
	f.updated = append(f.updated, slotID)
	f.updatedP = append(f.updatedP, p)
	return nil
}
func (f *fakeBlueprintStore) DeleteSlot(_ context.Context, _, slotID string, _ blueprintsmodule.AIAudit) error {
	f.deleted = append(f.deleted, slotID)
	return nil
}
func (f *fakeBlueprintStore) ValidatePayload(_ context.Context, _ string, p blueprintsdomain.SlotPayload) map[string]string {
	if f.validate != nil {
		return f.validate(p)
	}
	return nil
}
func (f *fakeBlueprintStore) SessionTargetExam(context.Context, string, string) (string, error) {
	return f.target, nil
}
func (f *fakeBlueprintStore) CPElements(context.Context, string, string) (map[string]string, error) {
	return f.cpElements, nil
}

func newTestRegistry(store blueprintStore, access collabdomain.ResourceAccess) blueprintToolRegistry {
	return blueprintToolRegistry{
		store:    store,
		tenantID: "tenant-1",
		resolveAccess: func(context.Context, string) (collabdomain.ResourceAccess, error) {
			return access, nil
		},
	}
}

func examReq() chatagent.Request {
	return chatagent.Request{ActiveEntities: map[string]string{"examId": "exam-1"}}
}

func fullAccess() collabdomain.ResourceAccess { return collabdomain.RoleAccess(collabdomain.RoleOwner) }

func validCreateArgs() string {
	return `{"slots":[{"elemen_cp":"Bilangan","capaian_pembelajaran":"Di akhir fase E ...","tujuan_pembelajaran":"Melalui pengamatan, peserta didik dapat menerapkan sifat bilangan berpangkat dengan tepat","materi_pokok":"Bilangan berpangkat","cognitive_level":"C3","question_type":"Pilihan Ganda","points":10,"indikator_soal":"Disajikan data, peserta didik dapat menghitung dengan tepat"}]}`
}

func TestBlueprintToolsAlwaysAdvertised(t *testing.T) {
	reg := newTestRegistry(&fakeBlueprintStore{}, fullAccess())
	// Save-from-anywhere: the four tools are advertised even without an active
	// exam, since they now accept an explicit exam_id.
	if specs := reg.Specs(chatagent.Request{}); len(specs) != 4 {
		t.Fatalf("expected 4 tools regardless of active exam, got %d", len(specs))
	}
}

func TestCreateSlotsIgnoresUnadvertisedExamIDArgument(t *testing.T) {
	store := &fakeBlueprintStore{ref: blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-42", Status: "draft"}, target: "exam-session"}
	var accessedExam string
	reg := blueprintToolRegistry{
		store:    store,
		tenantID: "tenant-1",
		userID:   "user-1",
		resolveAccess: func(_ context.Context, examID string) (collabdomain.ResourceAccess, error) {
			accessedExam = examID
			return fullAccess(), nil
		},
	}
	args := `{"exam_id":"exam-untrusted","slots":[{"elemen_cp":"Bilangan","capaian_pembelajaran":"CP","tujuan_pembelajaran":"peserta didik dapat X dengan tepat","materi_pokok":"M","cognitive_level":"C3","question_type":"Uraian","points":5,"indikator_soal":"Disajikan Y, peserta didik dapat X"}]}`
	_, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{Name: createSlotsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if accessedExam != "exam-session" {
		t.Fatalf("expected trusted session target, got %q", accessedExam)
	}
}

func TestResolveExamIDFallsBackToSessionTarget(t *testing.T) {
	store := &fakeBlueprintStore{ref: blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "draft"}, target: "exam-sess"}
	var accessed string
	reg := blueprintToolRegistry{
		store:    store,
		tenantID: "tenant-1",
		userID:   "user-1",
		resolveAccess: func(_ context.Context, examID string) (collabdomain.ResourceAccess, error) {
			accessed = examID
			return fullAccess(), nil
		},
	}
	// No active exam, no exam_id arg → resolves to the session's target exam.
	_, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{Name: listSlotsToolName})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if accessed != "exam-sess" {
		t.Fatalf("expected session-target exam-sess, got %q", accessed)
	}
}

func TestCreateSlotsSuccess(t *testing.T) {
	store := &fakeBlueprintStore{ref: blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "draft"}}
	reg := newTestRegistry(store, fullAccess())
	res, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c", Name: createSlotsToolName, Arguments: validCreateArgs()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.inserted) != 1 || len(store.inserted[0]) != 1 {
		t.Fatalf("expected one slot inserted, got %#v", store.inserted)
	}
	got := store.inserted[0][0]
	if got.QuestionType == nil || *got.QuestionType != "multiple_choice" {
		t.Fatalf("question_type not normalized to enum: %#v", got.QuestionType)
	}
	if !strings.Contains(res.Content, "BERHASIL") || !strings.Contains(res.Content, "/app/exams/") {
		t.Fatalf("expected success + view link, got: %s", res.Content)
	}
}

func TestCreateSlotsMissingFieldGivesGuidance(t *testing.T) {
	store := &fakeBlueprintStore{
		ref:        blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "draft"},
		cpElements: map[string]string{"bilangan": "CP bilangan"},
	}
	reg := newTestRegistry(store, fullAccess())
	// CP is expanded fine, but TP/materi/indikator/level/bentuk/points missing.
	res, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{
		Name:      createSlotsToolName,
		Arguments: `{"subject":"Matematika","phase":"E","slots":[{"elemen_cp":"Bilangan"}]}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.inserted) != 0 {
		t.Fatal("must not insert an incomplete slot")
	}
	if !strings.Contains(res.Content, "tidak lengkap") {
		t.Fatalf("expected completeness guidance, got: %s", res.Content)
	}
}

func TestCreateSlotsSurfacesValidationError(t *testing.T) {
	store := &fakeBlueprintStore{
		ref: blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "draft"},
		validate: func(blueprintsdomain.SlotPayload) map[string]string {
			return map[string]string{"elemenCp": "harus dari kurikulum resmi"}
		},
	}
	reg := newTestRegistry(store, fullAccess())
	res, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{Name: createSlotsToolName, Arguments: validCreateArgs()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.inserted) != 0 {
		t.Fatal("must not insert on validation failure")
	}
	if store.ensureCalls != 0 {
		t.Fatal("must validate all slots before creating an empty blueprint")
	}
	if !strings.Contains(res.Content, "validasi") {
		t.Fatalf("expected validation guidance, got: %s", res.Content)
	}
}

func TestCreateSlotsRejectedWhenLocked(t *testing.T) {
	store := &fakeBlueprintStore{ref: blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "locked"}}
	reg := newTestRegistry(store, fullAccess())
	_, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{Name: createSlotsToolName, Arguments: validCreateArgs()})
	if err == nil || !strings.Contains(err.Error(), "terkunci") {
		t.Fatalf("expected locked rejection, got %v", err)
	}
}

func TestCreateSlotsCreatesBlueprintWhenAbsent(t *testing.T) {
	store := &fakeBlueprintStore{refErr: errors.New("no blueprint"), ensureID: "bp-new"}
	reg := newTestRegistry(store, fullAccess())
	_, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{Name: createSlotsToolName, Arguments: validCreateArgs()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.inserted) != 1 {
		t.Fatal("expected slot inserted into freshly-ensured blueprint")
	}
}

func TestUpdateSlotResolvesPosition(t *testing.T) {
	store := &fakeBlueprintStore{
		ref:     blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "draft"},
		posToID: map[int]string{3: "slot-3"},
	}
	reg := newTestRegistry(store, fullAccess())
	_, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{
		Name:      updateSlotToolName,
		Arguments: `{"position":3,"changes":{"cognitive_level":"C5"}}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.updated) != 1 || store.updated[0] != "slot-3" {
		t.Fatalf("expected update of slot-3, got %#v", store.updated)
	}
}

func TestUpdateSlotUnknownPosition(t *testing.T) {
	store := &fakeBlueprintStore{ref: blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "draft"}, posToID: map[int]string{}}
	reg := newTestRegistry(store, fullAccess())
	res, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{
		Name:      updateSlotToolName,
		Arguments: `{"position":9,"changes":{"cognitive_level":"C5"}}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.updated) != 0 || !strings.Contains(res.Content, "tidak ditemukan") {
		t.Fatalf("expected not-found guidance, got: %s / %#v", res.Content, store.updated)
	}
}

func TestUpdateSlotExpandsCPFromMaster(t *testing.T) {
	store := &fakeBlueprintStore{
		ref:        blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "draft"},
		posToID:    map[int]string{2: "slot-2"},
		cpElements: map[string]string{"aljabar": "Di akhir fase E, peserta didik dapat ... (verbatim)"},
	}
	reg := newTestRegistry(store, fullAccess())
	_, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{
		Name:      updateSlotToolName,
		Arguments: `{"position":2,"subject":"Matematika","phase":"E","changes":{"elemen_cp":"Aljabar"}}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.updatedP) != 1 || store.updatedP[0].CapaianPembelajaran == nil || *store.updatedP[0].CapaianPembelajaran != "Di akhir fase E, peserta didik dapat ... (verbatim)" {
		t.Fatalf("expected CP filled from master, got %#v", store.updatedP)
	}
}

func TestUpdateSlotElemenCPWithoutSubjectPhaseRejected(t *testing.T) {
	store := &fakeBlueprintStore{
		ref:     blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "draft"},
		posToID: map[int]string{2: "slot-2"},
	}
	reg := newTestRegistry(store, fullAccess())
	res, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{
		Name:      updateSlotToolName,
		Arguments: `{"position":2,"changes":{"elemen_cp":"Aljabar"}}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || len(store.updated) != 0 || !strings.Contains(res.Content, "subject") {
		t.Fatalf("expected rejection asking for subject+phase, got %q / %#v", res.Content, store.updated)
	}
}

func TestUpdateSlotUnknownElementRejected(t *testing.T) {
	store := &fakeBlueprintStore{
		ref:        blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "draft"},
		posToID:    map[int]string{2: "slot-2"},
		cpElements: map[string]string{"bilangan": "CP bilangan"},
	}
	reg := newTestRegistry(store, fullAccess())
	res, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{
		Name:      updateSlotToolName,
		Arguments: `{"position":2,"subject":"Matematika","phase":"E","changes":{"elemen_cp":"Trigonometri"}}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || len(store.updated) != 0 || !strings.Contains(res.Content, "tidak ada di CP master") {
		t.Fatalf("expected unknown-element rejection, got %q / %#v", res.Content, store.updated)
	}
}

func TestDeleteSlotResolvesPosition(t *testing.T) {
	store := &fakeBlueprintStore{
		ref:     blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "draft"},
		posToID: map[int]string{2: "slot-2"},
	}
	reg := newTestRegistry(store, fullAccess())
	_, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{Name: deleteSlotToolName, Arguments: `{"position":2}`})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.deleted) != 1 || store.deleted[0] != "slot-2" {
		t.Fatalf("expected delete of slot-2, got %#v", store.deleted)
	}
}

func TestListSlotsFormatsExistingAsOneBasedPosition(t *testing.T) {
	elem := "Bilangan"
	tp := "peserta didik dapat X"
	store := &fakeBlueprintStore{slots: []blueprintsmodule.SlotRow{{Position: 0, ElemenCP: &elem, TujuanPembelajaran: &tp}}}
	reg := newTestRegistry(store, fullAccess())
	res, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{Name: listSlotsToolName})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Content, "Nomor 1") || !strings.Contains(res.Content, "Bilangan") {
		t.Fatalf("unexpected list output: %s", res.Content)
	}
	if !strings.Contains(res.Content, "Konten soal: belum") {
		t.Fatalf("expected content status in list output: %s", res.Content)
	}
}

func TestMutationDeniedWithoutAccess(t *testing.T) {
	store := &fakeBlueprintStore{ref: blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "draft"}}
	reg := newTestRegistry(store, collabdomain.RoleAccess(collabdomain.RoleViewer)) // read-only
	_, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{Name: createSlotsToolName, Arguments: validCreateArgs()})
	if err == nil || !strings.Contains(err.Error(), "akses") {
		t.Fatalf("expected access denial, got %v", err)
	}
	if len(store.inserted) != 0 {
		t.Fatal("must not insert without write access")
	}
}

func TestExecuteWithoutExamTargetErrors(t *testing.T) {
	reg := newTestRegistry(&fakeBlueprintStore{}, fullAccess())
	// No active exam, no arg, no session target → must ask to find/create first.
	_, err := reg.Execute(context.Background(), chatagent.Request{}, chatagent.ToolCall{Name: listSlotsToolName})
	if err == nil || !strings.Contains(err.Error(), "exam target") {
		t.Fatalf("expected no-exam-target error, got %v", err)
	}
}

func TestFormatValidationErrorsIsDeterministic(t *testing.T) {
	got := formatValidationErrors(map[string]string{"zeta": "last", "alpha": "first"})
	if got != "alpha: first; zeta: last" {
		t.Fatalf("unexpected deterministic validation order: %q", got)
	}
}

func TestNormalizeQuestionType(t *testing.T) {
	cases := map[string]string{
		"Pilihan Ganda": "multiple_choice",
		"Benar-Salah":   "true_false",
		"Isian Singkat": "short_answer",
		"Uraian":        "essay",
		"essay":         "essay",
		"tidak dikenal": "",
	}
	for in, want := range cases {
		if got := normalizeQuestionType(in); got != want {
			t.Fatalf("normalizeQuestionType(%q)=%q, want %q", in, got, want)
		}
	}
}

// Server-side CP expansion: a save without per-slot CP text gets the verbatim
// CP filled from the master by element name — the model never re-transmits it.
func TestCreateSlotsExpandsCPFromMaster(t *testing.T) {
	store := &fakeBlueprintStore{
		ref:        blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "draft"},
		cpElements: map[string]string{"bilangan": "Di akhir fase E, peserta didik dapat menggeneralisasi sifat bilangan berpangkat."},
	}
	reg := newTestRegistry(store, fullAccess())
	args := `{"subject":"Matematika","phase":"E","slots":[{"elemen_cp":"Bilangan","tujuan_pembelajaran":"Melalui pengamatan pola, peserta didik dapat menerapkan sifat bilangan berpangkat dengan tepat","materi_pokok":"Bilangan berpangkat","cognitive_level":"C3","question_type":"Pilihan Ganda","points":10,"indikator_soal":"Disajikan tabel, peserta didik dapat menghitung dengan tepat"}]}`
	_, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c", Name: createSlotsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.inserted) != 1 || len(store.inserted[0]) != 1 {
		t.Fatalf("expected one slot inserted, got %#v", store.inserted)
	}
	got := store.inserted[0][0]
	if got.CapaianPembelajaran == nil || !strings.Contains(*got.CapaianPembelajaran, "menggeneralisasi sifat bilangan") {
		t.Fatalf("CP not expanded from master: %#v", got.CapaianPembelajaran)
	}
}

func TestCreateSlotsUnknownElementRejectedNotInserted(t *testing.T) {
	store := &fakeBlueprintStore{
		ref:        blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "draft"},
		cpElements: map[string]string{"bilangan": "CP bilangan"},
	}
	reg := newTestRegistry(store, fullAccess())
	args := `{"subject":"Matematika","phase":"E","slots":[{"elemen_cp":"Elemen Karangan","tujuan_pembelajaran":"tp","materi_pokok":"m","cognitive_level":"C3","question_type":"Uraian","points":5,"indikator_soal":"Disajikan x, peserta didik dapat y"}]}`
	res, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c", Name: createSlotsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.inserted) != 0 {
		t.Fatal("unknown element must not insert anything")
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "Elemen Karangan") {
		t.Fatalf("expected rejection naming the element, got: %s", res.Content)
	}
}

func TestCreateSlotsMissingSubjectPhaseRejectedWhenCPEmpty(t *testing.T) {
	store := &fakeBlueprintStore{ref: blueprintsmodule.ExamBlueprintRef{BlueprintID: "bp-1", Status: "draft"}}
	reg := newTestRegistry(store, fullAccess())
	args := `{"slots":[{"elemen_cp":"Bilangan","tujuan_pembelajaran":"tp","materi_pokok":"m","cognitive_level":"C3","question_type":"Uraian","points":5,"indikator_soal":"Disajikan x, peserta didik dapat y"}]}`
	res, err := reg.Execute(context.Background(), examReq(), chatagent.ToolCall{ID: "c", Name: createSlotsToolName, Arguments: args})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.inserted) != 0 || res.Outcome != "rejected" || !strings.Contains(res.Content, "subject") {
		t.Fatalf("expected rejection asking for subject/phase, got: %s", res.Content)
	}
}
