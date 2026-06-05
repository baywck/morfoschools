package blueprint

import "context"

type Store interface {
	LoadContext(ctx context.Context, req Request) (Context, error)
	LoadAuditFacts(ctx context.Context, tenantID, examID string) (AuditFacts, error)
	LoadDraftLedger(ctx context.Context, tenantID, sessionID, examID string) (DraftLedger, error)
	LoadSlotsByPosition(ctx context.Context, tenantID, examID string, positions []int) ([]SlotSummary, error)
	BuildSlotEdits(ctx context.Context, req Request, slots []SlotSummary) ([]SlotEdit, error)
	SaveDraftEntry(ctx context.Context, entry DraftEntry) error
	CreateProposal(ctx context.Context, req Request, plan ProposalPlan) (ProposalRef, error)
}

type LLM interface {
	Complete(ctx context.Context, req LLMRequest) (LLMResponse, error)
	CompleteJSON(ctx context.Context, req LLMRequest, out any) error
}

type LLMRequest struct {
	SystemPrompt string
	UserPrompt   string
	Context      Context
	Mode         Mode
}

type LLMResponse struct {
	Content string
	Tokens  int
}
