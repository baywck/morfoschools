package blueprint

import (
	"fmt"

	domainblueprints "morfoschools/backend/internal/domain/blueprints"
)

const (
	WorkflowCreateBlueprintSlots = domainblueprints.WorkflowCreateBlueprintSlots
	WorkflowEditBlueprintSlots   = domainblueprints.WorkflowEditBlueprintSlots
)

func BuildCreateProposalPlanFromDraft(ledger DraftLedger, message string, policy Policy) (ProposalPlan, error) {
	entry, ok := LatestActiveDraft(ledger)
	if !ok {
		return ProposalPlan{}, fmt.Errorf("no active draft ledger entry")
	}
	positions := ExtractSlotPositions(message)
	slots := SelectSlots(entry, positions)
	if len(slots) == 0 {
		return ProposalPlan{}, fmt.Errorf("no draft slots match requested positions")
	}
	return domainblueprints.BuildCreateProposalPlanFromSlots(slots, proposalPolicy(policy))
}

func BuildEditProposalPlanFromRequestedSlots(before []SlotSummary, after []SlotDraft, policy Policy) (ProposalPlan, error) {
	return domainblueprints.BuildEditProposalPlanFromRequestedSlots(before, after, proposalPolicy(policy))
}

func BuildEditProposalPlanFromSlotEdits(items []SlotEdit, policy Policy) (ProposalPlan, error) {
	return domainblueprints.BuildEditProposalPlanFromSlotEdits(items, proposalPolicy(policy))
}

func ValidateProposalPlan(plan ProposalPlan, policy Policy) error {
	return domainblueprints.ValidateProposalPlan(plan, proposalPolicy(policy))
}

func proposalPolicy(policy Policy) domainblueprints.ProposalPolicy {
	return domainblueprints.ProposalPolicy{MaxProposalSlots: policy.MaxProposalSlots}
}
