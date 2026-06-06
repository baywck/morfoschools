package blueprint

import (
	"context"
	"testing"
)

type draftTestStore struct {
	saved  DraftEntry
	ledger DraftLedger
}

func (s *draftTestStore) LoadContext(ctx context.Context, req Request) (Context, error) {
	return Context{}, nil
}
func (s *draftTestStore) LoadAuditFacts(ctx context.Context, tenantID, examID string) (AuditFacts, error) {
	return AuditFacts{}, nil
}
func (s *draftTestStore) LoadDraftLedger(ctx context.Context, tenantID, sessionID, examID string) (DraftLedger, error) {
	return s.ledger, nil
}
func (s *draftTestStore) LoadSlotsByPosition(ctx context.Context, tenantID, examID string, positions []int) ([]SlotSummary, error) {
	return nil, nil
}
func (s *draftTestStore) BuildSlotEdits(ctx context.Context, req Request, slots []SlotSummary) ([]SlotEdit, error) {
	return nil, nil
}
func (s *draftTestStore) SaveDraftEntry(ctx context.Context, entry DraftEntry) error {
	s.saved = entry
	return nil
}
func (s *draftTestStore) CreateProposal(ctx context.Context, req Request, plan ProposalPlan) (ProposalRef, error) {
	return ProposalRef{}, nil
}

type draftTestLLM struct{}

func (l draftTestLLM) Complete(ctx context.Context, req LLMRequest) (LLMResponse, error) {
	return LLMResponse{}, nil
}
func (l draftTestLLM) CompleteJSON(ctx context.Context, req LLMRequest, out any) error {
	switch v := out.(type) {
	case *TurnIntentJSONOutput:
		if req.Mode == ModeDiscuss && req.UserPrompt != "buatkan 1 slot" {
			*v = TurnIntentJSONOutput{Intent: IntentReviseActiveDraft, Confidence: 0.95}
		} else {
			*v = TurnIntentJSONOutput{Intent: IntentDraftBlueprintSlots, Confidence: 0.95}
		}
	case *SlotDraftJSONOutput:
		level := "C4"
		qtype := "multiple_choice"
		if req.Mode == ModeReviseDraft {
			level = "C6"
			qtype = "essay"
		}
		*v = SlotDraftJSONOutput{Topic: "Teks editorial", Slots: []SlotDraft{{Position: 1, CapaianPembelajaran: "CP resmi Membaca", ElemenCP: "Membaca", TujuanPembelajaran: "Peserta didik dapat menganalisis struktur teks editorial berdasarkan kriteria struktur teks dengan tepat.", MateriPokok: "Struktur teks editorial", CognitiveLevel: level, IndikatorSoal: "Disajikan teks editorial, peserta didik dapat menganalisis struktur teks dengan tepat.", QuestionType: qtype, Points: 1}}}
	}
	return nil
}

func TestAgentDraftUsesJSONAndSavesLedger(t *testing.T) {
	store := &draftTestStore{}
	agent := New(Deps{Policy: DefaultPolicy, Store: store, LLM: draftTestLLM{}})
	resp, err := agent.Handle(context.Background(), Request{SessionID: "session-1", ExamID: "exam-1", Route: "/app/exams/1/kisi-kisi", Message: "buatkan 1 slot"})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.saved.Slots) != 1 || store.saved.Slots[0].ElemenCP != "Membaca" {
		t.Fatalf("saved = %#v", store.saved)
	}
	if resp.Message.Content == "" || resp.Message.Content == "{}" {
		t.Fatalf("unexpected content: %q", resp.Message.Content)
	}
}

func TestPositionDraftSlotsAfterExisting(t *testing.T) {
	slots := positionDraftSlotsAfterExisting([]SlotDraft{{Position: 1}, {Position: 2}}, 5)
	if slots[0].Position != 6 || slots[1].Position != 7 {
		t.Fatalf("positions = %#v", slots)
	}
}
