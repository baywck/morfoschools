package agentruntime

import "context"

type Queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) Row
}

type Row interface {
	Scan(dest ...any) error
}

type CreateProposalInput struct {
	TenantID  string
	UserID    string
	SessionID string
	Workflow  string
	Args      []byte
	Preview   string
}

func CreateProposal(ctx context.Context, db Queryer, input CreateProposalInput) (string, error) {
	var nullableSession any = nil
	if input.SessionID != "" {
		nullableSession = input.SessionID
	}
	var proposalID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO agent_proposals (tenant_id, user_id, session_id, workflow, args, preview, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, now() + interval '30 minutes')
		RETURNING id::text`, input.TenantID, input.UserID, nullableSession, input.Workflow, input.Args, input.Preview).Scan(&proposalID); err != nil {
		return "", err
	}
	return proposalID, nil
}
