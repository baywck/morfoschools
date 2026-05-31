package blueprint

import "fmt"

const (
	WorkflowCreateBlueprintSlots = "create_blueprint_slots"
	WorkflowEditBlueprintSlots   = "edit_blueprint_slots"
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
	if policy.MaxProposalSlots > 0 && len(slots) > policy.MaxProposalSlots {
		return ProposalPlan{}, fmt.Errorf("proposal slot count %d exceeds max %d", len(slots), policy.MaxProposalSlots)
	}
	return ProposalPlan{Workflow: WorkflowCreateBlueprintSlots, Source: ProposalSourceDraftLedger, Slots: slots}, nil
}

func BuildEditProposalPlanFromRequestedSlots(before []SlotSummary, after []SlotDraft, policy Policy) (ProposalPlan, error) {
	if len(before) == 0 || len(after) == 0 {
		return ProposalPlan{}, fmt.Errorf("edit proposal requires before and after slots")
	}
	if len(before) != len(after) {
		return ProposalPlan{}, fmt.Errorf("edit proposal before/after slot count mismatch")
	}
	items := make([]SlotEdit, 0, len(after))
	for i := range after {
		diff := BuildSlotEditDiff(SlotSummaryComparable(before[i]), SlotDraftComparable(after[i]))
		items = append(items, SlotEdit{SlotID: before[i].ID, Before: before[i], After: after[i], Diff: diff})
	}
	return BuildEditProposalPlanFromSlotEdits(items, policy)
}

func BuildEditProposalPlanFromSlotEdits(items []SlotEdit, policy Policy) (ProposalPlan, error) {
	if len(items) == 0 {
		return ProposalPlan{}, fmt.Errorf("edit proposal requires at least one slot edit")
	}
	if policy.MaxProposalSlots > 0 && len(items) > policy.MaxProposalSlots {
		return ProposalPlan{}, fmt.Errorf("proposal slot count %d exceeds max %d", len(items), policy.MaxProposalSlots)
	}
	for i, item := range items {
		if item.SlotID == "" {
			return ProposalPlan{}, fmt.Errorf("slot edit %d missing slot id", i+1)
		}
		if len(item.Diff) == 0 {
			return ProposalPlan{}, fmt.Errorf("slot edit %d has no meaningful changes", i+1)
		}
	}
	return ProposalPlan{Workflow: WorkflowEditBlueprintSlots, Source: ProposalSourceDB, Items: items}, nil
}

func ValidateProposalPlan(plan ProposalPlan, policy Policy) error {
	if plan.Workflow == "" {
		return fmt.Errorf("proposal workflow is required")
	}
	if plan.Workflow != WorkflowCreateBlueprintSlots && plan.Workflow != WorkflowEditBlueprintSlots {
		return fmt.Errorf("unsupported blueprint proposal workflow %q", plan.Workflow)
	}
	count := len(plan.Slots) + len(plan.Items)
	if count == 0 {
		return fmt.Errorf("proposal plan has no slots")
	}
	if policy.MaxProposalSlots > 0 && count > policy.MaxProposalSlots {
		return fmt.Errorf("proposal slot count %d exceeds max %d", count, policy.MaxProposalSlots)
	}
	return nil
}
