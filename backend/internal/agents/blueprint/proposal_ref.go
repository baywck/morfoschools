package blueprint

func NewProposalRef(proposalID, workflow, preview string) ProposalRef {
	return ProposalRef{ID: proposalID, ProposalID: proposalID, Workflow: workflow, ToolName: workflow, Preview: preview, ConfirmationText: preview}
}
