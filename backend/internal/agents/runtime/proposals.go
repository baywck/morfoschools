package agentruntime

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

type Queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) Row
}

type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type Store interface {
	Queryer
	Execer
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

type PendingProposal struct {
	ID        string
	TenantID  string
	Workflow  string
	Args      json.RawMessage
	Status    string
	ExpiresAt time.Time
	CreatedAt time.Time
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

func LoadProposalForUser(ctx context.Context, db Queryer, proposalID, userID string) (PendingProposal, error) {
	var p PendingProposal
	p.ID = proposalID
	err := db.QueryRowContext(ctx, `
		SELECT workflow, args, tenant_id::text, status, expires_at
		  FROM agent_proposals
		 WHERE id=$1 AND user_id=$2`, proposalID, userID).Scan(&p.Workflow, &p.Args, &p.TenantID, &p.Status, &p.ExpiresAt)
	return p, err
}

func LoadLatestPendingProposal(ctx context.Context, db Queryer, tenantID, userID, sessionID string) (PendingProposal, error) {
	var p PendingProposal
	err := db.QueryRowContext(ctx, `
		SELECT id::text, workflow, args, expires_at, created_at
		  FROM agent_proposals
		 WHERE tenant_id=$1 AND user_id=$2 AND session_id=$3 AND status='pending'
		 ORDER BY created_at DESC
		 LIMIT 1`, tenantID, userID, sessionID).Scan(&p.ID, &p.Workflow, &p.Args, &p.ExpiresAt, &p.CreatedAt)
	p.TenantID = tenantID
	p.Status = "pending"
	return p, err
}

func MarkExpired(ctx context.Context, db Execer, proposalID string) error {
	_, err := db.ExecContext(ctx, `UPDATE agent_proposals SET status='expired' WHERE id=$1`, proposalID)
	return err
}

func MarkFailed(ctx context.Context, db Execer, proposalID, message string, result []byte) error {
	_, err := db.ExecContext(ctx, `UPDATE agent_proposals SET status='failed', error=$2, result=$3 WHERE id=$1`, proposalID, message, result)
	return err
}

func MarkConfirmed(ctx context.Context, db Execer, proposalID string, result []byte) error {
	_, err := db.ExecContext(ctx, `UPDATE agent_proposals SET status='confirmed', confirmed_at=now(), result=$2 WHERE id=$1`, proposalID, result)
	return err
}

func ExpirePendingBySession(ctx context.Context, db Execer, sessionID string) error {
	_, err := db.ExecContext(ctx, `UPDATE agent_proposals SET status='expired' WHERE session_id=$1 AND status='pending'`, sessionID)
	return err
}

func CancelPendingForUser(ctx context.Context, db Execer, proposalID, userID string) error {
	_, err := db.ExecContext(ctx, `UPDATE agent_proposals SET status='cancelled', cancelled_at=now() WHERE id=$1 AND user_id=$2 AND status='pending'`, proposalID, userID)
	return err
}
