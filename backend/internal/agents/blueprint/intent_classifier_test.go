package blueprint

import (
	"context"
	"testing"
)

type intentTestLLM struct{ intent TurnIntent }

func (l intentTestLLM) Complete(ctx context.Context, req LLMRequest) (LLMResponse, error) {
	return LLMResponse{}, nil
}
func (l intentTestLLM) CompleteJSON(ctx context.Context, req LLMRequest, out any) error {
	*out.(*TurnIntentJSONOutput) = TurnIntentJSONOutput{Intent: l.intent, Confidence: 0.95}
	return nil
}

func TestIsDraftAcceptanceMessageAcceptsNaturalSaveRequest(t *testing.T) {
	if !IsDraftAcceptanceMessage("simpan kisi-kisi tersebut") {
		t.Fatal("expected natural save request to be accepted")
	}
}

func TestClassifyTurnUsesLLMSemanticAcceptanceForActiveDraft(t *testing.T) {
	agent := New(Deps{Policy: DefaultPolicy, LLM: intentTestLLM{intent: IntentCreateProposalFromActiveDraft}})
	ctx := Context{Drafts: DraftLedger{Version: 1, Entries: []DraftEntry{{ID: "draft-1", Status: DraftStatusActive, Slots: []SlotDraft{{Position: 1}}}}}}
	mode := agent.classifyTurn(context.Background(), Request{Message: "yes simpan", ExamID: "exam-1"}, ctx)
	if mode != ModeCreateProposal {
		t.Fatalf("mode = %s, want %s", mode, ModeCreateProposal)
	}
}

func TestClassifyTurnRevisionBeatsAcceptance(t *testing.T) {
	agent := New(Deps{Policy: DefaultPolicy, LLM: intentTestLLM{intent: IntentReviseActiveDraft}})
	ctx := Context{Drafts: DraftLedger{Version: 1, Entries: []DraftEntry{{ID: "draft-1", Status: DraftStatusActive, Slots: []SlotDraft{{Position: 1}}}}}}
	mode := agent.classifyTurn(context.Background(), Request{Message: "ya tapi slot 1 revisi dulu", ExamID: "exam-1"}, ctx)
	if mode != ModeReviseDraft {
		t.Fatalf("mode = %s, want %s", mode, ModeReviseDraft)
	}
}

func TestClassifyTurnDoesNotCreateProposalWithoutDraft(t *testing.T) {
	agent := New(Deps{Policy: DefaultPolicy, LLM: intentTestLLM{intent: IntentCreateProposalFromActiveDraft}})
	mode := agent.classifyTurn(context.Background(), Request{Message: "y", ExamID: "exam-1"}, Context{})
	if mode != ModeDiscuss {
		t.Fatalf("mode = %s, want %s", mode, ModeDiscuss)
	}
}
