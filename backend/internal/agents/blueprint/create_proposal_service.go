package blueprint

import "context"

type CreateSlotsProposalInput[T any] struct {
	Request     Request
	Plan        ProposalPlan
	InitialArgs T
}

type CreateSlotsProposalDeps[T any] struct {
	ApplyCurriculum func(context.Context, T) (T, error)
	Prepare         func(context.Context, T) (T, map[string]string, error)
	Encode          func(T) ([]byte, error)
	Preview         func(context.Context, T) string
	Persist         PersistProposalFunc
	Workflow        string
	InvalidFields   func(map[string]string) error
}

func CreateSlotsProposal[T any](ctx context.Context, input CreateSlotsProposalInput[T], deps CreateSlotsProposalDeps[T]) (ProposalRef, error) {
	args := input.InitialArgs
	if deps.ApplyCurriculum != nil {
		updated, err := deps.ApplyCurriculum(ctx, args)
		if err != nil {
			return ProposalRef{}, err
		}
		args = updated
	}
	if deps.Prepare != nil {
		updated, fields, err := deps.Prepare(ctx, args)
		if err != nil {
			return ProposalRef{}, err
		}
		if len(fields) > 0 {
			if deps.InvalidFields != nil {
				return ProposalRef{}, deps.InvalidFields(fields)
			}
			return ProposalRef{}, nil
		}
		args = updated
	}
	raw, err := deps.Encode(args)
	if err != nil {
		return ProposalRef{}, err
	}
	preview := deps.Preview(ctx, args)
	return PersistProposalRef(ctx, PersistProposalInput{TenantID: input.Request.TenantID, UserID: input.Request.UserID, SessionID: input.Request.SessionID, Workflow: deps.Workflow, Args: raw, Preview: preview}, deps.Persist)
}
