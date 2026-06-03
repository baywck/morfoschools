package agentruntime

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type ProviderSettingsRow struct {
	BaseURL       string
	EncryptedKey  string
	DefaultModel  sql.NullString
	Available     []byte
	ChatbotModels []byte
	AllowedRoles  []string
	Enabled       bool
	UpdatedAt     time.Time
}

type EnabledProviderRow struct {
	BaseURL       string
	EncryptedKey  string
	DefaultModel  string
	ChatbotModels []byte
	Available     []byte
	AllowedRoles  []string
}

func SetUserProviderEnabled(ctx context.Context, db Execer, userID string, enabled bool) error {
	_, err := db.ExecContext(ctx, `UPDATE user_ai_provider_settings SET enabled=$2, updated_at=now() WHERE user_id=$1`, userID, enabled)
	return err
}

func SetTenantProviderEnabled(ctx context.Context, db Execer, tenantID, userID string, enabled bool) error {
	_, err := db.ExecContext(ctx, `UPDATE tenant_ai_provider_settings SET enabled=$3, updated_by=$2, updated_at=now() WHERE tenant_id=$1`, tenantID, userID, enabled)
	return err
}

func LoadUserProviderSettings(ctx context.Context, db Queryer, userID string) (ProviderSettingsRow, error) {
	var row ProviderSettingsRow
	err := db.QueryRowContext(ctx, `SELECT base_url, encrypted_api_key, default_model, available_models, chatbot_models, enabled, updated_at FROM user_ai_provider_settings WHERE user_id=$1`, userID).Scan(&row.BaseURL, &row.EncryptedKey, &row.DefaultModel, &row.Available, &row.ChatbotModels, &row.Enabled, &row.UpdatedAt)
	return row, err
}

func LoadTenantProviderSettings(ctx context.Context, db Queryer, tenantID string) (ProviderSettingsRow, error) {
	var row ProviderSettingsRow
	var roles pgStringArray
	err := db.QueryRowContext(ctx, `SELECT base_url, encrypted_api_key, default_model, available_models, chatbot_models, allowed_roles, enabled, updated_at FROM tenant_ai_provider_settings WHERE tenant_id=$1`, tenantID).Scan(&row.BaseURL, &row.EncryptedKey, &row.DefaultModel, &row.Available, &row.ChatbotModels, &roles, &row.Enabled, &row.UpdatedAt)
	row.AllowedRoles = []string(roles)
	return row, err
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

func LoadEnabledUserProvider(ctx context.Context, db Queryer, userID string) (EnabledProviderRow, error) {
	var row EnabledProviderRow
	err := db.QueryRowContext(ctx, `SELECT base_url, encrypted_api_key, COALESCE(default_model,''), chatbot_models, available_models FROM user_ai_provider_settings WHERE user_id=$1 AND enabled=true`, userID).Scan(&row.BaseURL, &row.EncryptedKey, &row.DefaultModel, &row.ChatbotModels, &row.Available)
	return row, err
}

func LoadEnabledTenantProvider(ctx context.Context, db Queryer, tenantID string) (EnabledProviderRow, error) {
	var row EnabledProviderRow
	var allowed pgStringArray
	err := db.QueryRowContext(ctx, `SELECT base_url, encrypted_api_key, COALESCE(default_model,''), allowed_roles, chatbot_models, available_models FROM tenant_ai_provider_settings WHERE tenant_id=$1 AND enabled=true`, tenantID).Scan(&row.BaseURL, &row.EncryptedKey, &row.DefaultModel, &allowed, &row.ChatbotModels, &row.Available)
	row.AllowedRoles = []string(allowed)
	return row, err
}

type pgStringArray []string

func (a *pgStringArray) Scan(src any) error {
	if src == nil {
		*a = []string{}
		return nil
	}
	var s string
	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return fmt.Errorf("unsupported array source")
	}
	s = strings.Trim(s, "{}")
	if s == "" {
		*a = []string{}
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.Trim(strings.TrimSpace(p), `"`))
	}
	*a = out
	return nil
}
