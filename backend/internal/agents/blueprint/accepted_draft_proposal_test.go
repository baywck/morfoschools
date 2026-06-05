package blueprint

import (
	"context"
	"testing"
)

type acceptedDraftStore struct {
	ledger  DraftLedger
	created bool
}

func (s *acceptedDraftStore) LoadContext(ctx context.Context, req Request) (Context, error) {
	return Context{}, nil
}
func (s *acceptedDraftStore) LoadAuditFacts(ctx context.Context, tenantID, examID string) (AuditFacts, error) {
	return AuditFacts{}, nil
}
func (s *acceptedDraftStore) LoadDraftLedger(ctx context.Context, tenantID, sessionID, examID string) (DraftLedger, error) {
	return s.ledger, nil
}
func (s *acceptedDraftStore) LoadSlotsByPosition(ctx context.Context, tenantID, examID string, positions []int) ([]SlotSummary, error) {
	return nil, nil
}
func (s *acceptedDraftStore) BuildSlotEdits(ctx context.Context, req Request, slots []SlotSummary) ([]SlotEdit, error) {
	return nil, nil
}
func (s *acceptedDraftStore) SaveDraftEntry(ctx context.Context, entry DraftEntry) error { return nil }
func (s *acceptedDraftStore) CreateProposal(ctx context.Context, req Request, plan ProposalPlan) (ProposalRef, error) {
	s.created = true
	return ProposalRef{ID: "proposal-1", ProposalID: "proposal-1", Preview: "PROPOSAL PREVIEW"}, nil
}

type acceptedDraftLLM struct{}

func (l acceptedDraftLLM) Complete(ctx context.Context, req LLMRequest) (LLMResponse, error) {
	return LLMResponse{Content: "LLM SHOULD NOT RUN"}, nil
}
func (l acceptedDraftLLM) CompleteJSON(ctx context.Context, req LLMRequest, out any) error {
	return nil
}

func TestAgentCreatesProposalDirectlyFromAcceptedDraft(t *testing.T) {
	store := &acceptedDraftStore{ledger: DraftLedger{Version: 1, Entries: []DraftEntry{{ID: "draft-1", Status: DraftStatusActive, Slots: []SlotDraft{{Position: 1, CapaianPembelajaran: "CP", ElemenCP: "Menyimak", TujuanPembelajaran: "TP", MateriPokok: "Materi", CognitiveLevel: "C4", IndikatorSoal: "Indikator", QuestionType: "essay", Points: 1}}}}}}
	agent := New(Deps{Policy: DefaultPolicy, Store: store, LLM: acceptedDraftLLM{}})
	resp, err := agent.Handle(context.Background(), Request{TenantID: "tenant-1", SessionID: "session-1", ExamID: "exam-1", Message: "simpan kisi-kisi tersebut"})
	if err != nil {
		t.Fatal(err)
	}
	if !store.created {
		t.Fatal("proposal was not created")
	}
	if resp.Message.Content != "PROPOSAL PREVIEW" {
		t.Fatalf("content = %q", resp.Message.Content)
	}
}
