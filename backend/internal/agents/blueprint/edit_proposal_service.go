package blueprint

import "context"

type EditSlotsProposalInput[T any] struct {
	Request Request
	Plan    ProposalPlan
	Items   []T
	Preview string
}

type EditSlotsProposalDeps[T any] struct {
	Workflow func([]T) string
	Encode   func([]T) ([]byte, error)
	Persist  PersistProposalFunc
}

func EditSlotsProposal[T any](ctx context.Context, input EditSlotsProposalInput[T], deps EditSlotsProposalDeps[T]) (ProposalRef, error) {
	workflow := deps.Workflow(input.Items)
	raw, err := deps.Encode(input.Items)
	if err != nil {
		return ProposalRef{}, err
	}
	return PersistProposalRef(ctx, PersistProposalInput{TenantID: input.Request.TenantID, UserID: input.Request.UserID, SessionID: input.Request.SessionID, Workflow: workflow, Args: raw, Preview: input.Preview}, deps.Persist)
}
