package agentruntime

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"morfoschools/backend/internal/platform/ai"
)

type ProviderSettingsRequest struct {
	BaseURL       string   `json:"baseUrl"`
	APIKey        string   `json:"apiKey"`
	DefaultModel  string   `json:"defaultModel"`
	ChatbotModels []string `json:"chatbotModels"`
	AllowedRoles  []string `json:"allowedRoles"`
	Enabled       *bool    `json:"enabled"`
}

type EncryptProviderKeyFunc func(string) (string, error)

type FetchProviderModelsFunc func(context.Context, string, string) ([]ai.ModelInfo, map[string]string, error)

type SaveUserAISettingsInput struct {
	UserID            string
	EffectiveTenantID string
	Request           ProviderSettingsRequest
	Encrypt           EncryptProviderKeyFunc
	Decrypt           DecryptProviderKeyFunc
	FetchModels       FetchProviderModelsFunc
}

type SaveTenantAISettingsInput struct {
	TenantID    string
	UserID      string
	Request     ProviderSettingsRequest
	Encrypt     EncryptProviderKeyFunc
	Decrypt     DecryptProviderKeyFunc
	FetchModels FetchProviderModelsFunc
}

const MaskedAIKey = "*********************Jks"

func SaveUserAISettings(ctx context.Context, db Store, input SaveUserAISettingsInput) (ProviderSettingsResponse, map[string]string, error) {
	req := input.Request
	fields := ai.ValidateProviderRequest(req.BaseURL, req.APIKey)
	if len(fields) > 0 {
		return ProviderSettingsResponse{}, fields, nil
	}
	apiKey, fields, err := ResolveSubmittedAPIKey(ctx, db, "user", input.UserID, req.APIKey, input.Decrypt)
	if len(fields) > 0 || err != nil {
		return ProviderSettingsResponse{}, fields, err
	}
	fetchModels := input.FetchModels
	if fetchModels == nil {
		fetchModels = ai.FetchModels
	}
	models, fields, err := fetchModels(ctx, req.BaseURL, apiKey)
	if len(fields) > 0 || err != nil {
		return ProviderSettingsResponse{}, fields, err
	}
	defaultModel := ai.ChooseDefaultModel(req.DefaultModel, models)
	chatbotModels := ai.FilterModelIDs(req.ChatbotModels, models)
	encrypted, err := input.Encrypt(apiKey)
	if err != nil {
		return ProviderSettingsResponse{}, nil, err
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	modelsJSON, _ := json.Marshal(models)
	chatbotJSON, _ := json.Marshal(chatbotModels)
	if err := SaveUserProviderSettings(ctx, db, SaveUserProviderSettingsInput{UserID: input.UserID, TenantID: input.EffectiveTenantID, BaseURL: strings.TrimRight(req.BaseURL, "/"), EncryptedKey: encrypted, DefaultModel: defaultModel, Available: modelsJSON, ChatbotModels: chatbotJSON, Enabled: enabled}); err != nil {
		return ProviderSettingsResponse{}, nil, err
	}
	settings, err := LoadUserProviderSettings(ctx, db, input.UserID)
	if err != nil {
		return ProviderSettingsResponse{}, nil, err
	}
	return UserProviderSettingsResponse(settings), nil, nil
}

func SaveTenantAISettings(ctx context.Context, db Store, input SaveTenantAISettingsInput) (ProviderSettingsResponse, map[string]string, error) {
	req := input.Request
	fields := ai.ValidateProviderRequest(req.BaseURL, req.APIKey)
	if len(fields) > 0 {
		return ProviderSettingsResponse{}, fields, nil
	}
	apiKey, fields, err := ResolveSubmittedAPIKey(ctx, db, "tenant", input.TenantID, req.APIKey, input.Decrypt)
	if len(fields) > 0 || err != nil {
		return ProviderSettingsResponse{}, fields, err
	}
	fetchModels := input.FetchModels
	if fetchModels == nil {
		fetchModels = ai.FetchModels
	}
	models, fields, err := fetchModels(ctx, req.BaseURL, apiKey)
	if len(fields) > 0 || err != nil {
		return ProviderSettingsResponse{}, fields, err
	}
	defaultModel := ai.ChooseDefaultModel(req.DefaultModel, models)
	chatbotModels := ai.FilterModelIDs(req.ChatbotModels, models)
	encrypted, err := input.Encrypt(apiKey)
	if err != nil {
		return ProviderSettingsResponse{}, nil, err
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	modelsJSON, _ := json.Marshal(models)
	chatbotJSON, _ := json.Marshal(chatbotModels)
	roles := SanitizeRoleSlugs(req.AllowedRoles)
	if err := SaveTenantProviderSettings(ctx, db, SaveTenantProviderSettingsInput{TenantID: input.TenantID, UserID: input.UserID, BaseURL: strings.TrimRight(req.BaseURL, "/"), EncryptedKey: encrypted, DefaultModel: defaultModel, Available: modelsJSON, ChatbotModels: chatbotJSON, AllowedRoles: roles, Enabled: enabled}); err != nil {
		return ProviderSettingsResponse{}, nil, err
	}
	settings, err := LoadTenantProviderSettings(ctx, db, input.TenantID)
	if err != nil {
		return ProviderSettingsResponse{}, nil, err
	}
	return TenantProviderSettingsResponse(settings), nil, nil
}

func ResolveSubmittedAPIKey(ctx context.Context, db Queryer, scope, id, submitted string, decrypt DecryptProviderKeyFunc) (string, map[string]string, error) {
	if submitted != MaskedAIKey {
		return strings.TrimSpace(submitted), nil, nil
	}
	var encrypted string
	var err error
	if scope == "user" {
		encrypted, err = LoadUserEncryptedProviderKey(ctx, db, id)
	} else {
		encrypted, err = LoadTenantEncryptedProviderKey(ctx, db, id)
	}
	if err == sql.ErrNoRows {
		return "", map[string]string{"apiKey": "API Key is required"}, nil
	}
	if err != nil {
		return "", nil, err
	}
	apiKey, err := decrypt(encrypted)
	return apiKey, nil, err
}

func SanitizeRoleSlugs(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, role := range in {
		role = strings.TrimSpace(role)
		if role != "" && !seen[role] {
			out = append(out, role)
			seen[role] = true
		}
	}
	return out
}
