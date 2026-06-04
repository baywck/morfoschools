package app

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"strings"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	agentruntime "morfoschools/backend/internal/agents/runtime"
	"morfoschools/backend/internal/platform/ai"
	"morfoschools/backend/internal/platform/secretbox"
)

type aiProviderSettingsResponse = agentruntime.ProviderSettingsResponse

type aiProviderSettingsRequest = agentruntime.ProviderSettingsRequest

type resolvedAIProvider = ai.Provider

func (a *App) registerAIProviderSettingsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/ai/settings", a.handleGetMyAISettings)
	mux.HandleFunc("PUT /api/v1/ai/settings", a.handleSaveMyAISettings)
	mux.HandleFunc("PATCH /api/v1/ai/settings", a.handlePatchMyAISettings)
	mux.HandleFunc("GET /api/v1/ai/tenant-settings", a.handleGetTenantAISettings)
	mux.HandleFunc("PUT /api/v1/ai/tenant-settings", a.handleSaveTenantAISettings)
	mux.HandleFunc("PATCH /api/v1/ai/tenant-settings", a.handlePatchTenantAISettings)
	mux.HandleFunc("GET /api/v1/tenants/{id}/ai-settings", a.handleGetTenantAISettings)
	mux.HandleFunc("PUT /api/v1/tenants/{id}/ai-settings", a.handleSaveTenantAISettings)
	mux.HandleFunc("PATCH /api/v1/tenants/{id}/ai-settings", a.handlePatchTenantAISettings)
	mux.HandleFunc("GET /api/v1/ai/models", a.handleListAIModels)
}

func (a *App) handleGetMyAISettings(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	settings, err := a.loadUserAISettings(r.Context(), auth.UserID)
	if err != nil {
		a.logger.Error("load user ai settings failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "ai_settings_failed", "Could not load AI settings", r)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (a *App) handleSaveMyAISettings(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	var req aiProviderSettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	settings, fields, err := a.saveUserAISettings(r.Context(), auth, req)
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}
	if err != nil {
		a.logger.Error("save user ai settings failed", "error", err)
		writeErrorJSON(w, http.StatusBadGateway, "ai_provider_check_failed", "Could not validate AI provider", r)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (a *App) handlePatchMyAISettings(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if req.Enabled == nil {
		writeValidationError(w, map[string]string{"enabled": "Enabled is required"}, r)
		return
	}
	err := agentruntime.SetUserProviderEnabled(r.Context(), a.db, auth.UserID, *req.Enabled)
	if err != nil {
		a.logger.Error("patch user ai settings failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "ai_settings_failed", "Could not update AI settings", r)
		return
	}
	settings, _ := a.loadUserAISettings(r.Context(), auth.UserID)
	writeJSON(w, http.StatusOK, settings)
}

func (a *App) handleGetTenantAISettings(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "tenants:write") {
		return
	}
	tenantID := a.aiSettingsTenantID(r)
	if tenantID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "tenant_required", "Tenant is required", r)
		return
	}
	settings, err := a.loadTenantAISettings(r.Context(), tenantID)
	if err != nil {
		a.logger.Error("load tenant ai settings failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "ai_settings_failed", "Could not load tenant AI settings", r)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (a *App) handleSaveTenantAISettings(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "tenants:write") {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	auth := AuthFromContext(r.Context())
	tenantID := a.aiSettingsTenantID(r)
	if tenantID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "tenant_required", "Tenant is required", r)
		return
	}
	var req aiProviderSettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	settings, fields, err := a.saveTenantAISettings(r.Context(), auth, tenantID, req)
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}
	if err != nil {
		a.logger.Error("save tenant ai settings failed", "error", err)
		writeErrorJSON(w, http.StatusBadGateway, "ai_provider_check_failed", "Could not validate AI provider", r)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (a *App) handlePatchTenantAISettings(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "tenants:write") {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	auth := AuthFromContext(r.Context())
	tenantID := a.aiSettingsTenantID(r)
	if tenantID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "tenant_required", "Tenant is required", r)
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if req.Enabled == nil {
		writeValidationError(w, map[string]string{"enabled": "Enabled is required"}, r)
		return
	}
	err := agentruntime.SetTenantProviderEnabled(r.Context(), a.db, tenantID, auth.UserID, *req.Enabled)
	if err != nil {
		a.logger.Error("patch tenant ai settings failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "ai_settings_failed", "Could not update tenant AI settings", r)
		return
	}
	settings, _ := a.loadTenantAISettings(r.Context(), tenantID)
	writeJSON(w, http.StatusOK, settings)
}

func (a *App) handleListAIModels(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	tenantID := ""
	if auth.EffectiveTenantID != nil {
		tenantID = *auth.EffectiveTenantID
	}
	provider, err := a.resolveAIProvider(r.Context(), auth, tenantID)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"scope": "environment", "defaultModel": "MORFOSCHOOLS", "models": []orchestrator.ModelInfo{{ID: "MORFOSCHOOLS"}}})
		return
	}
	models := provider.Models
	if len(models) == 0 && provider.DefaultModel != "" {
		models = []orchestrator.ModelInfo{{ID: provider.DefaultModel}}
	}
	writeJSON(w, http.StatusOK, map[string]any{"scope": provider.Scope, "defaultModel": provider.DefaultModel, "models": models})
}

func (a *App) aiSettingsTenantID(r *http.Request) string {
	if id := strings.TrimSpace(r.PathValue("id")); id != "" {
		return id
	}
	if auth := AuthFromContext(r.Context()); auth != nil && auth.EffectiveTenantID != nil {
		return *auth.EffectiveTenantID
	}
	return ""
}

func (a *App) loadUserAISettings(ctx context.Context, userID string) (aiProviderSettingsResponse, error) {
	settings, err := agentruntime.LoadUserProviderSettings(ctx, a.db, userID)
	if err == sql.ErrNoRows {
		return agentruntime.EmptyUserProviderSettingsResponse(), nil
	}
	if err != nil {
		return aiProviderSettingsResponse{}, err
	}
	return agentruntime.UserProviderSettingsResponse(settings), nil
}

func (a *App) loadTenantAISettings(ctx context.Context, tenantID string) (aiProviderSettingsResponse, error) {
	settings, err := agentruntime.LoadTenantProviderSettings(ctx, a.db, tenantID)
	if err == sql.ErrNoRows {
		return agentruntime.EmptyTenantProviderSettingsResponse(), nil
	}
	if err != nil {
		return aiProviderSettingsResponse{}, err
	}
	return agentruntime.TenantProviderSettingsResponse(settings), nil
}

func (a *App) saveUserAISettings(ctx context.Context, auth *AuthContext, req aiProviderSettingsRequest) (aiProviderSettingsResponse, map[string]string, error) {
	tenantID := ""
	if auth.EffectiveTenantID != nil {
		tenantID = *auth.EffectiveTenantID
	}
	return agentruntime.SaveUserAISettings(ctx, a.db, agentruntime.SaveUserAISettingsInput{UserID: auth.UserID, EffectiveTenantID: tenantID, Request: req, Encrypt: a.encryptAIKey, Decrypt: a.decryptAIKey, FetchModels: ai.FetchModels})
}

func (a *App) saveTenantAISettings(ctx context.Context, auth *AuthContext, tenantID string, req aiProviderSettingsRequest) (aiProviderSettingsResponse, map[string]string, error) {
	return agentruntime.SaveTenantAISettings(ctx, a.db, agentruntime.SaveTenantAISettingsInput{TenantID: tenantID, UserID: auth.UserID, Request: req, Encrypt: a.encryptAIKey, Decrypt: a.decryptAIKey, FetchModels: ai.FetchModels})
}

func (a *App) resolveAIProvider(ctx context.Context, auth *AuthContext, tenantID string) (resolvedAIProvider, error) {
	if auth != nil && auth.UserID != "" {
		if provider, ok := agentruntime.ResolveUserAIProvider(ctx, a.db, auth.UserID, a.decryptAIKey); ok {
			return provider, nil
		}
	}
	if tenantID != "" && auth != nil {
		if provider, ok := agentruntime.ResolveTenantAIProvider(ctx, a.db, tenantID, auth.Roles, a.decryptAIKey); ok {
			return provider, nil
		}
	}
	baseURL := strings.TrimRight(os.Getenv("AI_BASE_URL"), "/")
	apiKey := os.Getenv("AI_API_KEY")
	model := os.Getenv("AI_MODEL")
	if model == "" {
		model = "MORFOSCHOOLS"
	}
	if baseURL == "" || apiKey == "" {
		return resolvedAIProvider{}, fmt.Errorf("AI_BASE_URL/AI_API_KEY is not configured")
	}
	return resolvedAIProvider{Scope: "environment", BaseURL: baseURL, APIKey: apiKey, DefaultModel: model, Models: []ai.ModelInfo{{ID: model}}}, nil
}

func (a *App) callLLMWithProvider(ctx context.Context, provider resolvedAIProvider, messages []llmMessage) (*llmResponse, error) {
	return ai.Chat(ctx, provider, messages)
}

func (a *App) callLLMWithProviderOptions(ctx context.Context, provider resolvedAIProvider, messages []llmMessage, temperature float64, maxTokens int, extra map[string]any) (*llmResponse, error) {
	return ai.ChatWithOptions(ctx, provider, messages, temperature, maxTokens, extra)
}

func (a *App) encryptAIKey(plain string) (string, error) {
	return secretbox.Encrypt(plain, a.aiEncryptionKey())
}

func (a *App) decryptAIKey(encoded string) (string, error) {
	return secretbox.Decrypt(encoded, a.aiEncryptionKey())
}

func (a *App) aiEncryptionKey() [32]byte {
	seed := os.Getenv("AI_SETTINGS_ENCRYPTION_KEY")
	if seed == "" {
		seed = os.Getenv("AI_API_KEY")
	}
	if seed == "" {
		seed = "morfoschools-development-ai-settings-key"
	}
	return secretbox.KeyFromSeed(seed)
}
