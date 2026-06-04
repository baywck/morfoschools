package blueprint

import "context"

type PersistProposalInput struct {
	TenantID  string
	UserID    string
	SessionID string
	Workflow  string
	Args      []byte
	Preview   string
}

type PersistProposalFunc func(context.Context, PersistProposalInput) (string, error)

func PersistProposalRef(ctx context.Context, input PersistProposalInput, persist PersistProposalFunc) (ProposalRef, error) {
	proposalID, err := persist(ctx, input)
	if err != nil {
		return ProposalRef{}, err
	}
	return NewProposalRef(proposalID, input.Workflow, input.Preview), nil
}
