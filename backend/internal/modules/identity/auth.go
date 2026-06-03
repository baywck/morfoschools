package identity

import (
	"context"
	"database/sql"
)

type LoginUserRow struct {
	UserID          string
	DisplayName     string
	IsPlatformAdmin bool
	PasswordHash    string
}

type SessionRow struct {
	SessionID         string
	UserID            string
	EffectiveTenantID sql.NullString
	Email             string
	DisplayName       string
	IsPlatformAdmin   bool
}

type TenantSummary struct {
	ID                        string
	Name                      string
	Code                      string
	LogoURL                   *string
	SchoolType                string
	EnabledPhasesCSV          string
	IncludeVocationalSubjects bool
}

func LoadLoginUser(ctx context.Context, db Queryer, email string) (LoginUserRow, error) {
	var row LoginUserRow
	err := db.QueryRowContext(ctx,
		`SELECT u.id, u.display_name, u.is_platform_admin, pc.password_hash
		 FROM users u
		 JOIN password_credentials pc ON pc.user_id = u.id
		 WHERE u.email = $1 AND u.status = 'active'`,
		email,
	).Scan(&row.UserID, &row.DisplayName, &row.IsPlatformAdmin, &row.PasswordHash)
	return row, err
}

func LoadPrimaryTenantID(ctx context.Context, db Queryer, userID string) (string, error) {
	var tenantID string
	err := db.QueryRowContext(ctx,
		`SELECT tenant_id FROM tenant_memberships
		 WHERE user_id = $1 AND status = 'active' AND is_primary = true
		 LIMIT 1`,
		userID,
	).Scan(&tenantID)
	return tenantID, err
}

func CreateSession(ctx context.Context, db Execer, userID, tokenHash string, effectiveTenantID *string, ipAddress, userAgent string, expiresAt any) error {
	_, err := db.ExecContext(ctx,
		`INSERT INTO sessions (user_id, token_hash, effective_tenant_id, ip_address, user_agent, expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		userID, tokenHash, effectiveTenantID, ipAddress, userAgent, expiresAt,
	)
	return err
}

func DeleteSessionByTokenHash(ctx context.Context, db Execer, tokenHash string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func LoadSessionByTokenHash(ctx context.Context, db Queryer, tokenHash string) (SessionRow, error) {
	var row SessionRow
	err := db.QueryRowContext(ctx,
		`SELECT s.id, s.user_id, s.effective_tenant_id, u.email, u.display_name, u.is_platform_admin
		 FROM sessions s
		 JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = $1 AND s.expires_at > now() AND u.status = 'active'`,
		tokenHash,
	).Scan(&row.SessionID, &row.UserID, &row.EffectiveTenantID, &row.Email, &row.DisplayName, &row.IsPlatformAdmin)
	return row, err
}

func LoadTenantSummary(ctx context.Context, db Queryer, tenantID string) (TenantSummary, error) {
	var tenant TenantSummary
	err := db.QueryRowContext(ctx, `SELECT id, name, code, logo_url, school_type, array_to_string(enabled_phases, ','), include_vocational_subjects FROM tenants WHERE id = $1`, tenantID).Scan(&tenant.ID, &tenant.Name, &tenant.Code, &tenant.LogoURL, &tenant.SchoolType, &tenant.EnabledPhasesCSV, &tenant.IncludeVocationalSubjects)
	return tenant, err
}

func InsertAuditEvent(ctx context.Context, db Execer, tenantID *string, actorID, action, resourceType, resourceID, ipAddress, userAgent, requestID string) error {
	_, err := db.ExecContext(ctx,
		`INSERT INTO audit_events (tenant_id, actor_id, actor_type, action, resource_type, resource_id, ip_address, user_agent, request_id)
		 VALUES ($1, $2, 'user', $3, $4, $5, $6, $7, $8)`,
		tenantID, actorID, action, resourceType, resourceID, ipAddress, userAgent, requestID,
	)
	return err
}
