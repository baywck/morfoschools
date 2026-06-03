package identity

import (
	"context"
	"database/sql"
)

type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func ActiveTenantExists(ctx context.Context, db Queryer, tenantID string) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tenants WHERE id = $1 AND status = 'active')`, tenantID).Scan(&exists)
	return exists, err
}

func SetSessionEffectiveTenant(ctx context.Context, db Execer, sessionID, tenantID string) error {
	_, err := db.ExecContext(ctx, `UPDATE sessions SET effective_tenant_id = $1 WHERE id = $2`, tenantID, sessionID)
	return err
}
