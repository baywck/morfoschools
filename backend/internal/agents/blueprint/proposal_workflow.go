package blueprint

func IsEditProposalWorkflow(workflow string) bool {
	return workflow == WorkflowEditBlueprintSlots
}

func IsCreateProposalWorkflow(workflow string) bool {
	return workflow == WorkflowCreateBlueprintSlots
}

func ValidateCreateOrEditProposalPlan(plan ProposalPlan) error {
	return ValidateProposalPlan(plan, DefaultPolicy)
}
