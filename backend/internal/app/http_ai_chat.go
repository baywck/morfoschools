package app

import (
	"context"
	"strings"

	"morfoschools/backend/internal/platform/airuntime"
	"net/http"
)

func (a *App) registerAIChatRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/ai/chat", a.handleAIChat)
	mux.HandleFunc("POST /api/v1/ai/confirm", a.handleAIConfirm)
	mux.HandleFunc("POST /api/v1/ai/cancel", a.handleAICancel)
	mux.HandleFunc("GET /api/v1/ai/sessions", a.handleListAISessions)
	mux.HandleFunc("GET /api/v1/ai/sessions/{id}/messages", a.handleGetAISessionMessages)
	mux.HandleFunc("DELETE /api/v1/ai/sessions/{id}", a.handleDeleteAISession)
}

type aiChatRequest struct {
	SessionID string `json:"sessionId"`
	Message   string `json:"message"`
	Shadow    struct {
		Route          string            `json:"route"`
		ActiveEntities map[string]string `json:"activeEntities"`
	} `json:"shadow"`
}

func (a *App) resolveOrCreateSession(ctx context.Context, suppliedID, tenantID, userID, scopeKey string) (string, error) {
	return airuntime.ResolveOrCreateSession(ctx, airuntime.NewSQLStore(a.db), suppliedID, tenantID, userID, scopeKey)
}

func (a *App) handleAIChat(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	var req aiChatRequest
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Message is required", r)
		return
	}
	tenantID := ""
	if auth.EffectiveTenantID != nil {
		tenantID = *auth.EffectiveTenantID
	}
	scopeKey := deriveAIScopeKey(req.Shadow.ActiveEntities)
	sessionID, err := a.resolveOrCreateSession(r.Context(), req.SessionID, tenantID, auth.UserID, scopeKey)
	if err != nil {
		a.logger.Error("resolve ai session failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "ai_error", "Could not create session", r)
		return
	}
	_ = airuntime.AppendMessage(r.Context(), a.db, sessionID, "user", req.Message, 0)
	_ = airuntime.TouchSessionForUser(r.Context(), a.db, sessionID, auth.UserID)
	writeErrorJSON(w, http.StatusServiceUnavailable, "ai_agents_reset", "AI agents have been reset and are temporarily disabled", r)
}

func deriveAIScopeKey(active map[string]string) string {
	if active == nil {
		return "global"
	}
	for _, key := range []string{"examId", "examID", "exam_id"} {
		if value := strings.TrimSpace(active[key]); value != "" {
			return "exam:" + value
		}
	}
	return "global"
}
