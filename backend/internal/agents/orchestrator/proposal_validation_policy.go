package orchestrator

func ValidatePendingProposalFields(workflow Workflow, raw []byte, validate func([]byte) map[string]string) map[string]string {
	if !ShouldValidateCreateBlueprintSlotsProposal(workflow) || validate == nil {
		return nil
	}
	return validate(raw)
}
