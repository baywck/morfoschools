package agentruntime

import (
	"context"
	"database/sql"
)

func LoadUserAISettings(ctx context.Context, db Queryer, userID string) (ProviderSettingsResponse, error) {
	settings, err := LoadUserProviderSettings(ctx, db, userID)
	if err == sql.ErrNoRows {
		return EmptyUserProviderSettingsResponse(), nil
	}
	if err != nil {
		return ProviderSettingsResponse{}, err
	}
	return UserProviderSettingsResponse(settings), nil
}

func LoadTenantAISettings(ctx context.Context, db Queryer, tenantID string) (ProviderSettingsResponse, error) {
	settings, err := LoadTenantProviderSettings(ctx, db, tenantID)
	if err == sql.ErrNoRows {
		return EmptyTenantProviderSettingsResponse(), nil
	}
	if err != nil {
		return ProviderSettingsResponse{}, err
	}
	return TenantProviderSettingsResponse(settings), nil
}
