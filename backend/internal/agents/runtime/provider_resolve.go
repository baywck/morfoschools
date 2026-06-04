package agentruntime

import (
	"context"
	"slices"

	"morfoschools/backend/internal/platform/ai"
)

type DecryptProviderKeyFunc func(string) (string, error)

func ResolveUserAIProvider(ctx context.Context, db Queryer, userID string, decrypt DecryptProviderKeyFunc) (ai.Provider, bool) {
	provider, err := LoadEnabledUserProvider(ctx, db, userID)
	if err != nil {
		return ai.Provider{}, false
	}
	apiKey, err := decrypt(provider.EncryptedKey)
	if err != nil {
		return ai.Provider{}, false
	}
	models := ai.ParseModels(provider.ChatbotModels)
	if len(models) == 0 {
		models = ai.ParseModels(provider.Available)
	}
	return ai.Provider{Scope: "user", BaseURL: provider.BaseURL, APIKey: apiKey, DefaultModel: provider.DefaultModel, Models: models}, true
}

func ResolveTenantAIProvider(ctx context.Context, db Queryer, tenantID string, userRoles []string, decrypt DecryptProviderKeyFunc) (ai.Provider, bool) {
	provider, err := LoadEnabledTenantProvider(ctx, db, tenantID)
	if err != nil {
		return ai.Provider{}, false
	}
	if len(provider.AllowedRoles) > 0 && !rolesIntersect(provider.AllowedRoles, userRoles) {
		return ai.Provider{}, false
	}
	apiKey, err := decrypt(provider.EncryptedKey)
	if err != nil {
		return ai.Provider{}, false
	}
	models := ai.ParseModels(provider.ChatbotModels)
	if len(models) == 0 {
		models = ai.ParseModels(provider.Available)
	}
	return ai.Provider{Scope: "tenant", BaseURL: provider.BaseURL, APIKey: apiKey, DefaultModel: provider.DefaultModel, Models: models}, true
}

func rolesIntersect(allowed, current []string) bool {
	for _, role := range current {
		if slices.Contains(allowed, role) {
			return true
		}
	}
	return false
}
