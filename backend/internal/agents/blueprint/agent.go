package blueprint

import (
	"context"
	"fmt"
)

type Agent struct {
	policy Policy
	store  Store
	llm    LLM
}

type Deps struct {
	Policy Policy
	Store  Store
	LLM    LLM
}

func New(deps Deps) *Agent {
	policy := deps.Policy
	if policy.MaxProposalSlots == 0 {
		policy = DefaultPolicy
	}
	return &Agent{policy: policy, store: deps.Store, llm: deps.LLM}
}

func (a *Agent) CanHandle(req Request) bool {
	return CanHandle(req)
}

func (a *Agent) Handle(ctx context.Context, req Request) (Response, error) {
	if a.store == nil || a.llm == nil {
		return Response{}, fmt.Errorf("blueprint agent dependencies are not configured")
	}
	bpCtx, err := a.store.LoadContext(ctx, req)
	if err != nil {
		return Response{}, err
	}
	ledger, err := a.store.LoadDraftLedger(ctx, req.TenantID, req.SessionID, req.ExamID)
	if err != nil {
		return Response{}, err
	}
	bpCtx.Drafts = EnsureDraftLedgerVersion(ledger)
	if IsDraftAcceptanceMessage(req.Message) {
		if _, ok := LatestActiveDraft(bpCtx.Drafts); ok {
			return a.handleCreateProposal(ctx, req)
		}
	}
	mode := a.classifyTurn(ctx, req, bpCtx)
	if mode == ModeAudit {
		audit, err := a.store.LoadAuditFacts(ctx, req.TenantID, req.ExamID)
		if err != nil {
			return Response{}, err
		}
		bpCtx.Audit = &audit
	}
	if mode == ModeDraft {
		return a.handleDraft(ctx, req, bpCtx)
	}
	if mode == ModeReviseDraft {
		return a.handleReviseDraft(ctx, req, bpCtx)
	}
	if mode == ModeCreateProposal {
		return a.handleCreateProposal(ctx, req)
	}
	if mode == ModeEditProposal {
		return a.handleEditProposal(ctx, req)
	}
	prompt := a.promptForMode(mode)
	llmResp, err := a.llm.Complete(ctx, LLMRequest{SystemPrompt: prompt, UserPrompt: req.Message, Context: bpCtx, Mode: mode})
	if err != nil {
		return Response{}, err
	}
	return Response{Message: Message{Role: "assistant", Content: llmResp.Content}, Tokens: llmResp.Tokens}, nil
}

func (a *Agent) promptForMode(mode Mode) string {
	switch mode {
	case ModeDraft:
		return DraftPrompt(a.policy)
	case ModeAudit:
		return AuditPrompt(a.policy)
	case ModeReviseDraft, ModeEditProposal:
		return RevisionPrompt(a.policy)
	case ModeCreateProposal:
		return ProposalGuidancePrompt(a.policy)
	default:
		return SharedPolicyPrompt(a.policy)
	}
}
