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

func LoadUserEncryptedProviderKey(ctx context.Context, db Queryer, userID string) (string, error) {
	var encrypted string
	err := db.QueryRowContext(ctx, `SELECT encrypted_api_key FROM user_ai_provider_settings WHERE user_id=$1`, userID).Scan(&encrypted)
	return encrypted, err
}

func LoadTenantEncryptedProviderKey(ctx context.Context, db Queryer, tenantID string) (string, error) {
	var encrypted string
	err := db.QueryRowContext(ctx, `SELECT encrypted_api_key FROM tenant_ai_provider_settings WHERE tenant_id=$1`, tenantID).Scan(&encrypted)
	return encrypted, err
}
