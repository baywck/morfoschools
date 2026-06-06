package app

import (
	"context"
	blueprint "morfoschools/backend/internal/agents/blueprint"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	agentruntime "morfoschools/backend/internal/agents/runtime"
	"morfoschools/backend/internal/platform/ai"
	"net/http"
	"time"
)

func (a *App) registerAIChatRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/ai/chat", a.handleAIChat)
	mux.HandleFunc("POST /api/v1/ai/confirm", a.handleAgentConfirm)
	mux.HandleFunc("POST /api/v1/ai/cancel", a.handleAgentCancel)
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

func (a *App) tryHandleBlueprintAgentDiscussion(w http.ResponseWriter, r *http.Request, tenantID, userID string, roles []string, sessionID string, req aiChatRequest) bool {
	examID := orchestrator.ActiveExamID(req.Shadow.ActiveEntities)
	bpReq := blueprint.Request{
		TenantID:  tenantID,
		UserID:    userID,
		SessionID: sessionID,
		ExamID:    examID,
		Route:     req.Shadow.Route,
		Message:   req.Message,
		Shadow: blueprint.ShadowContext{
			Route:          req.Shadow.Route,
			ActiveEntities: req.Shadow.ActiveEntities,
		},
	}
	canHandle := blueprint.CanHandle(bpReq)
	isDraftAcceptance := blueprint.IsDraftAcceptanceMessage(req.Message)
	a.logger.Info("blueprint chat route check", "sessionID", sessionID, "tenantID", tenantID, "userID", userID, "examID", examID, "message", req.Message, "canHandle", canHandle, "draftAcceptance", isDraftAcceptance)
	if !canHandle {
		return false
	}
	if isDraftAcceptance {
		store := blueprintAgentStoreAdapter{app: a}
		ledger, err := store.LoadDraftLedger(r.Context(), tenantID, sessionID, examID)
		if err != nil {
			a.logger.Error("load blueprint draft ledger failed", "error", err)
			writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed", "Could not load blueprint draft", r)
			return true
		}
		_, hasActiveDraft := blueprint.LatestActiveDraft(ledger)
		for attempt := 1; !hasActiveDraft && attempt <= 5; attempt++ {
			time.Sleep(time.Duration(attempt*50) * time.Millisecond)
			ledger, err = store.LoadDraftLedger(r.Context(), tenantID, sessionID, examID)
			if err != nil {
				a.logger.Error("reload blueprint draft ledger failed", "error", err, "attempt", attempt)
				break
			}
			_, hasActiveDraft = blueprint.LatestActiveDraft(ledger)
		}
		a.logger.Info("blueprint accepted draft lookup", "sessionID", sessionID, "tenantID", tenantID, "examID", examID, "entries", len(ledger.Entries), "activeDraft", hasActiveDraft)
		if hasActiveDraft {
			plan, err := blueprint.BuildCreateProposalPlanFromDraft(ledger, req.Message, blueprint.DefaultPolicy)
			if err != nil {
				content := "Belum bisa membuat proposal kisi-kisi: " + err.Error()
				writeJSON(w, http.StatusOK, orchestrator.DiscussionChatResponse(content, sessionID, orchestrator.ZeroTokenUsage(), nil))
				return true
			}
			a.logger.Info("blueprint creating proposal from accepted draft", "sessionID", sessionID, "tenantID", tenantID, "examID", examID, "slots", len(plan.Slots))
			proposal, err := store.CreateProposal(r.Context(), bpReq, plan)
			if err != nil {
				a.logger.Error("create blueprint proposal from accepted draft failed", "error", err)
				writeErrorJSON(w, http.StatusInternalServerError, "proposal_failed", "Could not create blueprint proposal", r)
				return true
			}
			a.logger.Info("blueprint accepted draft proposal created", "sessionID", sessionID, "tenantID", tenantID, "examID", examID, "proposalID", proposal.ProposalID)
			content := proposal.Preview
			_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
			_ = agentruntime.TouchSessionForUser(r.Context(), a.db, sessionID, userID)
			writeJSON(w, http.StatusOK, orchestrator.DiscussionChatResponse(content, sessionID, orchestrator.ZeroTokenUsage(), nil))
			return true
		}
	}
	agent := blueprint.New(blueprint.Deps{
		Policy: blueprint.DefaultPolicy,
		Store:  blueprintAgentStoreAdapter{app: a},
		LLM:    blueprintAgentLLMAdapter{app: a, tenantID: tenantID, userID: userID, roles: roles},
	})
	resp, err := agent.Handle(r.Context(), bpReq)
	if err != nil {
		a.logger.Error("blueprint agent failed", "error", err)
		writeErrorJSON(w, http.StatusBadGateway, "ai_error", "AI service unavailable", r)
		return true
	}
	content, actions := blueprint.ExtractStructuredSuggestedActions(resp.Message.Content, blueprint.DefaultPolicy)
	sources := make([]orchestrator.SuggestedActionSource, 0, len(actions))
	for _, action := range actions {
		sources = append(sources, orchestrator.SuggestedActionSource{ID: action.ID, Label: action.Label, Type: action.Type, Message: action.Message})
	}
	outActions := orchestrator.SuggestedActionsFromSource(sources)
	if resp.Proposal == nil || resp.Proposal.ProposalID == "" {
		_ = agentruntime.ExpirePendingBySession(r.Context(), a.db, sessionID)
	}
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, resp.Tokens)
	_ = agentruntime.TouchSessionForUser(r.Context(), a.db, sessionID, userID)
	response := orchestrator.BlueprintAgentChatResponse(content, sessionID, resp.Tokens, outActions)
	if resp.Proposal != nil && resp.Proposal.ProposalID != "" {
		response["proposalId"] = resp.Proposal.ProposalID
		response["proposal"] = resp.Proposal
	}
	writeJSON(w, http.StatusOK, response)
	return true
}

func (a *App) resolveOrCreateSession(ctx context.Context, suppliedID, tenantID, userID, scopeKey string) (string, error) {
	// If the client does not supply a session id, always start a fresh
	// conversation. Do not resurrect the most recent scoped session here:
	// after the user clears chat history, frontend intentionally removes
	// its local session id, and reusing an older scoped session makes old
	// messages appear again after reload.
	return agentruntime.ResolveOrCreateSession(ctx, agentruntime.NewSQLStore(a.db), suppliedID, tenantID, userID, scopeKey)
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
	req.Message = orchestrator.NormalizeMessage(req.Message)
	if req.Message == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Message is required", r)
		return
	}
	tenantID := ""
	if auth.EffectiveTenantID != nil {
		tenantID = *auth.EffectiveTenantID
	}
	scopeKey := orchestrator.DeriveScopeKey(req.Shadow.ActiveEntities)
	sessionID, err := a.resolveOrCreateSession(r.Context(), req.SessionID, tenantID, auth.UserID, scopeKey)
	if err != nil {
		a.logger.Error("resolve ai session failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "ai_error", "Could not create session", r)
		return
	}
	req.SessionID = sessionID
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleUser(), req.Message, orchestrator.ZeroTokenUsage())
	if !(orchestrator.ActiveExamID(req.Shadow.ActiveEntities) != "" && blueprint.IsDraftAcceptanceMessage(req.Message)) {
		if a.tryConfirmLatestAgentProposalFromChat(w, r, tenantID, auth.UserID, sessionID, req.Message) {
			_ = agentruntime.TouchSessionForUser(r.Context(), a.db, sessionID, auth.UserID)
			return
		}
	}
	if a.tryHandleBlueprintAgentDiscussion(w, r, tenantID, auth.UserID, auth.Roles, sessionID, req) {
		return
	}
	if a.tryCreateAgentProposalFromIntent(w, r, tenantID, auth.UserID, sessionID, req) {
		_ = agentruntime.TouchSessionForUser(r.Context(), a.db, sessionID, auth.UserID)
		return
	}
	content, suggestedActions, totalTokens, err := a.callDiscussionLLM(r.Context(), sessionID, tenantID, auth.UserID, auth.Roles, req.Shadow.ActiveEntities, req.Message)
	if err != nil {
		a.logger.Error("discussion llm failed", "error", err)
		writeErrorJSON(w, http.StatusBadGateway, "ai_error", "AI service unavailable", r)
		return
	}
	// Reaching discussion means this turn was neither a confirm nor a new
	// proposal. Any still-pending proposal is now stale relative to the
	// ongoing conversation, so expire it. This prevents a later "simpan"
	// from silently confirming an unrelated proposal.
	_ = agentruntime.ExpirePendingBySession(r.Context(), a.db, sessionID)
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
	_ = agentruntime.TouchSessionForUser(r.Context(), a.db, sessionID, auth.UserID)
	writeJSON(w, http.StatusOK, orchestrator.DiscussionChatResponse(content, sessionID, totalTokens, suggestedActions))
}

func (a *App) callDiscussionLLM(ctx context.Context, sessionID, tenantID, userID string, roles []string, active map[string]string, userMessage string) (string, []orchestrator.SuggestedAction, int, error) {
	pack := a.buildAgentContextPack(ctx, tenantID, sessionID, active, userMessage)
	messages := []ai.Message{
		{Role: "system", Content: a.discussionSystemPrompt(ctx, tenantID, active)},
		{Role: "system", Content: "AgentContextPack JSON (gunakan sebagai memori kerja dan konteks nyata; jangan abaikan draft/keputusan sebelumnya): " + orchestrator.MustJSON(pack)},
	}
	for _, m := range pack.Recent {
		if len(pack.Blueprint.Slots) > 0 && m.Role == orchestrator.ChatMessageRoleAssistant() && orchestrator.IsStaleBlueprintContextClaim(m.Content) {
			continue
		}
		messages = append(messages, ai.Message{Role: m.Role, Content: m.Content})
	}
	messages = append(messages, ai.Message{Role: "system", Content: "Current AgentContextPack JSON di atas adalah sumber kebenaran terbaru dan mengalahkan recentMessages. Jika recentMessages berisi klaim lama seperti existingSlotCount=0, tidak punya akses langsung, data tidak termuat, atau meminta user menyalin slot, abaikan sebagai stale/invalid. Untuk slot kisi-kisi aktif, gunakan current AgentContextPack.blueprint.slots. Jika AgentContextPack.blueprintAudit.source='db', audit wajib berdasarkan blueprintAudit.topIssues karena itu hasil validasi DB deterministik; jangan mengklaim field valid/terisi jika audit DB menyatakan kosong/invalid."})
	if len(pack.Recent) == 0 || pack.Recent[len(pack.Recent)-1].Role != orchestrator.ChatMessageRoleUser() || !orchestrator.SameTrimmedMessage(pack.Recent[len(pack.Recent)-1].Content, userMessage) {
		messages = append(messages, ai.Message{Role: orchestrator.ChatMessageRoleUser(), Content: userMessage})
	}
	provider, err := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, Roles: roles, EffectiveTenantID: &tenantID}, tenantID)
	if err != nil {
		return "", nil, 0, err
	}
	resp, err := a.callLLMWithProviderOptions(ctx, provider, messages, 0.35, 12000, nil)
	if err != nil {
		return "", nil, 0, err
	}
	if len(resp.Choices) == 0 || !orchestrator.HasLLMContent(resp.Choices[0].Message.Content) {
		return "", nil, resp.Usage.TotalTokens, orchestrator.EmptyLLMResponseError()
	}
	out := orchestrator.TrimmedLLMContent(resp.Choices[0].Message.Content)
	content, actions := orchestrator.ExtractStructuredSuggestedActions(out)
	if len(actions) == 0 {
		actions = orchestrator.ExtractSuggestedActions(content)
	}
	return content, actions, resp.Usage.TotalTokens, nil
}

func (a *App) discussionSystemPrompt(ctx context.Context, tenantID string, active map[string]string) string {
	input := orchestrator.DiscussionPromptInput{}
	if examID := orchestrator.ActiveExamID(active); examID != "" && a.db != nil {
		if ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID); err == nil {
			input = orchestrator.DiscussionPromptFromExamCurriculum(examID, orchestrator.ExamCurriculumInputFromModule(ctxResp))
		}
	}
	return orchestrator.BuildDiscussionSystemPrompt(input)
}

func (a *App) callLLM(ctx context.Context, messages []ai.Message) (*ai.Response, error) {
	provider, err := a.resolveAIProvider(ctx, nil, "")
	if err != nil {
		return nil, err
	}
	return a.callLLMWithProvider(ctx, provider, messages)
}
