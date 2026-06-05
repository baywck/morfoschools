package blueprint

import (
	"context"
	"fmt"
)

func (a *Agent) handleCreateProposal(ctx context.Context, req Request) (Response, error) {
	ledger, err := a.store.LoadDraftLedger(ctx, req.TenantID, req.SessionID, req.ExamID)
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

func (a *Agent) handleEditProposal(ctx context.Context, req Request) (Response, error) {
	positions := ExtractSlotPositions(req.Message)
	if len(positions) == 0 {
		return Response{Message: Message{Role: "assistant", Content: "Sebutkan nomor slot yang mau direvisi, misalnya `ajukan proposal perbaikan slot 6, 7` atau `revisi slot 3`."}}, nil
	}
	slots, err := a.store.LoadSlotsByPosition(ctx, req.TenantID, req.ExamID, positions)
	if err != nil {
		return Response{}, err
	}
	if len(slots) != len(positions) {
		return Response{Message: Message{Role: "assistant", Content: "Sebagian slot yang diminta tidak ditemukan di kisi-kisi exam aktif. Periksa nomor slot lalu coba lagi."}}, nil
	}
	edits, err := a.store.BuildSlotEdits(ctx, req, slots)
	if err != nil {
		return Response{}, err
	}
	plan, err := BuildEditProposalPlanFromSlotEdits(edits, a.policy)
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
	return fmt.Sprintf("Belum bisa membuat proposal kisi-kisi: %s. Proposal dilakukan maksimal %d slot per batch. Minta saya revisi/buat draft dulu, atau ajukan slot tertentu seperti 'ajukan proposal slot 1-5'.", err.Error(), policy.MaxProposalSlots)
}
