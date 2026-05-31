package blueprint

import (
	"context"
	"fmt"
)

func (a *Agent) handleCreateProposal(ctx context.Context, req Request) (Response, error) {
	ledger, err := a.store.LoadDraftLedger(ctx, req.SessionID, req.ExamID)
	if err != nil {
		return Response{}, err
	}
	plan, err := BuildCreateProposalPlanFromDraft(ledger, req.Message, a.policy)
	if err != nil {
		return Response{Message: Message{Role: "assistant", Content: proposalPlanGuidance(err, a.policy)}}, nil
	}
	if err := ValidateProposalPlan(plan, a.policy); err != nil {
		return Response{Message: Message{Role: "assistant", Content: proposalPlanGuidance(err, a.policy)}}, nil
	}
	proposal, err := a.store.CreateProposal(ctx, req, plan)
	if err != nil {
		return Response{}, err
	}
	if proposal.ProposalID == "" {
		proposal.ProposalID = proposal.ID
	}
	return Response{Message: Message{Role: "assistant", Content: proposal.Preview}, Proposal: &proposal, ProposalIDs: []string{proposal.ProposalID}}, nil
}

func proposalPlanGuidance(err error, policy Policy) string {
	return fmt.Sprintf("Belum bisa membuat proposal kisi-kisi dari draft aktif: %s. Proposal dilakukan maksimal %d slot per batch. Minta saya revisi/buat draft dulu, atau ajukan slot tertentu seperti 'ajukan proposal slot 1-5'.", err.Error(), policy.MaxProposalSlots)
}
