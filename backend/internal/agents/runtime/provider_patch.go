package agentruntime

import "context"

func PatchUserAISettingsEnabled(ctx context.Context, db Store, userID string, enabled bool) (ProviderSettingsResponse, error) {
	if err := SetUserProviderEnabled(ctx, db, userID, enabled); err != nil {
		return ProviderSettingsResponse{}, err
	}
	settings, err := LoadUserAISettings(ctx, db, userID)
	if err != nil {
		return ProviderSettingsResponse{}, err
	}
	return settings, nil
}

func PatchTenantAISettingsEnabled(ctx context.Context, db Store, tenantID, userID string, enabled bool) (ProviderSettingsResponse, error) {
	if err := SetTenantProviderEnabled(ctx, db, tenantID, userID, enabled); err != nil {
		return ProviderSettingsResponse{}, err
	}
	settings, err := LoadTenantAISettings(ctx, db, tenantID)
	if err != nil {
		return ProviderSettingsResponse{}, err
	}
	return settings, nil
}
