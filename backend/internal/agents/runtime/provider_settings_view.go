package agentruntime

import (
	"database/sql"
	"time"

	"morfoschools/backend/internal/platform/ai"
)

type ProviderSettingsResponse struct {
	Scope           string         `json:"scope"`
	BaseURL         string         `json:"baseUrl"`
	HasAPIKey       bool           `json:"hasApiKey"`
	DefaultModel    string         `json:"defaultModel"`
	AvailableModels []ai.ModelInfo `json:"availableModels"`
	ChatbotModels   []ai.ModelInfo `json:"chatbotModels"`
	AllowedRoles    []string       `json:"allowedRoles,omitempty"`
	Enabled         bool           `json:"enabled"`
	UpdatedAt       string         `json:"updatedAt,omitempty"`
}

func EmptyUserProviderSettingsResponse() ProviderSettingsResponse {
	return ProviderSettingsResponse{Scope: "user", Enabled: false, AvailableModels: []ai.ModelInfo{}, ChatbotModels: []ai.ModelInfo{}}
}

func EmptyTenantProviderSettingsResponse() ProviderSettingsResponse {
	return ProviderSettingsResponse{Scope: "tenant", Enabled: false, AvailableModels: []ai.ModelInfo{}, ChatbotModels: []ai.ModelInfo{}, AllowedRoles: []string{}}
}

func UserProviderSettingsResponse(settings ProviderSettingsRow) ProviderSettingsResponse {
	return ProviderSettingsResponse{Scope: "user", BaseURL: settings.BaseURL, HasAPIKey: settings.EncryptedKey != "", DefaultModel: nullStringValue(settings.DefaultModel), AvailableModels: ai.ParseModels(settings.Available), ChatbotModels: ai.ParseModels(settings.ChatbotModels), Enabled: settings.Enabled, UpdatedAt: settings.UpdatedAt.Format(time.RFC3339)}
}

func TenantProviderSettingsResponse(settings ProviderSettingsRow) ProviderSettingsResponse {
	return ProviderSettingsResponse{Scope: "tenant", BaseURL: settings.BaseURL, HasAPIKey: settings.EncryptedKey != "", DefaultModel: nullStringValue(settings.DefaultModel), AvailableModels: ai.ParseModels(settings.Available), ChatbotModels: ai.ParseModels(settings.ChatbotModels), AllowedRoles: settings.AllowedRoles, Enabled: settings.Enabled, UpdatedAt: settings.UpdatedAt.Format(time.RFC3339)}
}

func nullStringValue(v sql.NullString) string {
	if !v.Valid {
		return ""
	}
	return v.String
}
