package agentruntime

import "context"

func SetUserProviderEnabled(ctx context.Context, db Execer, userID string, enabled bool) error {
	_, err := db.ExecContext(ctx, `UPDATE user_ai_provider_settings SET enabled=$2, updated_at=now() WHERE user_id=$1`, userID, enabled)
	return err
}

func SetTenantProviderEnabled(ctx context.Context, db Execer, tenantID, userID string, enabled bool) error {
	_, err := db.ExecContext(ctx, `UPDATE tenant_ai_provider_settings SET enabled=$3, updated_by=$2, updated_at=now() WHERE tenant_id=$1`, tenantID, userID, enabled)
	return err
}
