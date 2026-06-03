package agentruntime

import (
	"context"
	"database/sql"
	"database/sql/driver"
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

type SaveUserProviderSettingsInput struct {
	UserID        string
	TenantID      string
	BaseURL       string
	EncryptedKey  string
	DefaultModel  string
	Available     []byte
	ChatbotModels []byte
	Enabled       bool
}

type SaveTenantProviderSettingsInput struct {
	TenantID      string
	UserID        string
	BaseURL       string
	EncryptedKey  string
	DefaultModel  string
	Available     []byte
	ChatbotModels []byte
	AllowedRoles  []string
	Enabled       bool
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

func SaveUserProviderSettings(ctx context.Context, db Execer, input SaveUserProviderSettingsInput) error {
	_, err := db.ExecContext(ctx, `INSERT INTO user_ai_provider_settings (user_id, tenant_id, base_url, encrypted_api_key, default_model, available_models, chatbot_models, enabled) VALUES ($1, NULLIF($2,'')::uuid, $3, $4, $5, $6, $7, $8) ON CONFLICT (user_id) DO UPDATE SET tenant_id=EXCLUDED.tenant_id, base_url=EXCLUDED.base_url, encrypted_api_key=EXCLUDED.encrypted_api_key, default_model=EXCLUDED.default_model, available_models=EXCLUDED.available_models, chatbot_models=EXCLUDED.chatbot_models, enabled=EXCLUDED.enabled, updated_at=now()`, input.UserID, input.TenantID, input.BaseURL, input.EncryptedKey, input.DefaultModel, input.Available, input.ChatbotModels, input.Enabled)
	return err
}

func SaveTenantProviderSettings(ctx context.Context, db Execer, input SaveTenantProviderSettingsInput) error {
	_, err := db.ExecContext(ctx, `INSERT INTO tenant_ai_provider_settings (tenant_id, base_url, encrypted_api_key, default_model, available_models, chatbot_models, allowed_roles, enabled, created_by, updated_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9) ON CONFLICT (tenant_id) DO UPDATE SET base_url=EXCLUDED.base_url, encrypted_api_key=EXCLUDED.encrypted_api_key, default_model=EXCLUDED.default_model, available_models=EXCLUDED.available_models, chatbot_models=EXCLUDED.chatbot_models, allowed_roles=EXCLUDED.allowed_roles, enabled=EXCLUDED.enabled, updated_by=EXCLUDED.updated_by, updated_at=now()`, input.TenantID, input.BaseURL, input.EncryptedKey, input.DefaultModel, input.Available, input.ChatbotModels, pgStringArrayValue(input.AllowedRoles), input.Enabled, input.UserID)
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

type pgStringArrayValue []string

func (a pgStringArrayValue) Value() (driver.Value, error) {
	if len(a) == 0 {
		return "{}", nil
	}
	escaped := make([]string, len(a))
	for i, s := range a {
		escaped[i] = `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return "{" + strings.Join(escaped, ",") + "}", nil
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
