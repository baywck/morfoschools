package blueprint

import "testing"

func TestBuildCreateProposalPlanFromDraftSelectsRequestedSlots(t *testing.T) {
	ledger := DraftLedger{Version: 1, Entries: []DraftEntry{{Status: DraftStatusActive, Slots: []SlotDraft{{Position: 1}, {Position: 2}, {Position: 3}}}}}
	plan, err := BuildCreateProposalPlanFromDraft(ledger, "ajukan proposal slot 1, 3", DefaultPolicy)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Workflow != WorkflowCreateBlueprintSlots || plan.Source != ProposalSourceDraftLedger {
		t.Fatalf("plan = %#v", plan)
	}
	if len(plan.Slots) != 2 || plan.Slots[0].Position != 1 || plan.Slots[1].Position != 3 {
		t.Fatalf("slots = %#v", plan.Slots)
	}
}

func TestBuildCreateProposalPlanFromDraftRejectsTooManySlots(t *testing.T) {
	ledger := DraftLedger{Version: 1, Entries: []DraftEntry{{Status: DraftStatusActive, Slots: []SlotDraft{{Position: 1}, {Position: 2}, {Position: 3}, {Position: 4}, {Position: 5}, {Position: 6}}}}}
	_, err := BuildCreateProposalPlanFromDraft(ledger, "simpan draft ini", DefaultPolicy)
	if err == nil {
		t.Fatal("expected max slot error")
	}
}

func TestBuildEditProposalPlanHasNoDeletePath(t *testing.T) {
	plan, err := BuildEditProposalPlanFromRequestedSlots([]SlotSummary{{ID: "slot-1", Position: 1}}, []SlotDraft{{Position: 1, TujuanPembelajaran: "TP baru"}}, DefaultPolicy)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Workflow != WorkflowEditBlueprintSlots || len(plan.Items) != 1 {
		t.Fatalf("plan = %#v", plan)
	}
	if err := ValidateProposalPlan(plan, DefaultPolicy); err != nil {
		t.Fatal(err)
	}
}

func TestValidateProposalPlanRejectsUnsupportedWorkflow(t *testing.T) {
	err := ValidateProposalPlan(ProposalPlan{Workflow: "delete_blueprint_slots", Slots: []SlotDraft{{Position: 1}}}, DefaultPolicy)
	if err == nil {
		t.Fatal("expected unsupported workflow error")
	}
}
