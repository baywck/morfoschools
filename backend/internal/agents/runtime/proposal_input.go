package agentruntime

func NewCreateProposalInput(tenantID, userID, sessionID, workflow string, args []byte, preview string) CreateProposalInput {
	return CreateProposalInput{TenantID: tenantID, UserID: userID, SessionID: sessionID, Workflow: workflow, Args: args, Preview: preview}
}
