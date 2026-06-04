package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	examagent "morfoschools/backend/internal/agents/exam"
	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	examsmodule "morfoschools/backend/internal/modules/exams"
	subjectsmodule "morfoschools/backend/internal/modules/subjects"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
	"morfoschools/backend/internal/platform/secretbox"
	"net/http"
	"os"
	"strings"
	"time"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	agentruntime "morfoschools/backend/internal/agents/runtime"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	"morfoschools/backend/internal/platform/ai"
	"morfoschools/backend/internal/platform/textutil"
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
	if !blueprint.CanHandle(bpReq) {
		return false
	}
	mode := blueprint.Classify(bpReq)
	if mode == blueprint.ModeConfirm {
		return false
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
	_ = agentruntime.ExpirePendingBySession(r.Context(), a.db, sessionID)
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, resp.Tokens)
	_ = agentruntime.TouchSessionForTurn(r.Context(), a.db, sessionID)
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
	if a.tryConfirmLatestAgentProposalFromChat(w, r, tenantID, auth.UserID, sessionID, req.Message) {
		_ = agentruntime.TouchSessionForTurn(r.Context(), a.db, sessionID)
		return
	}
	if a.tryHandleBlueprintAgentDiscussion(w, r, tenantID, auth.UserID, auth.Roles, sessionID, req) {
		return
	}
	if a.tryCreateAgentProposalFromIntent(w, r, tenantID, auth.UserID, sessionID, req) {
		_ = agentruntime.TouchSessionForTurn(r.Context(), a.db, sessionID)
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
	_ = agentruntime.TouchSessionForTurn(r.Context(), a.db, sessionID)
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

func (a *App) handleListAISessions(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}

	// Optional ?scope=exam:<uuid>|blueprint:<uuid>|global filter so the
	// chat panel can list only sessions relevant to the page the user
	// is on. Empty scope = all of this user's sessions.
	scope := orchestrator.ScopeQueryValue(r.URL.Query().Get("scope"))

	sessions, err := agentruntime.ListSessions(r.Context(), agentruntime.NewSQLStore(a.db), auth.UserID, scope)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed", "Could not load sessions", r)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": sessions})
}

// handleAICancel cancels a pending proposal
func (a *App) handleAICancel(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	var req struct {
		ProposalID string `json:"proposalId"`
	}
	if err := readJSON(r, &req); err != nil || req.ProposalID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "proposalId is required", r)
		return
	}

	_ = agentruntime.CancelPendingActionForUser(r.Context(), a.db, req.ProposalID, auth.UserID)

	writeJSON(w, http.StatusOK, map[string]any{"status": "cancelled"})
}

// handleGetAISessionMessages returns messages for a session
func (a *App) handleGetAISessionMessages(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}

	sessionID := r.PathValue("id")
	if sessionID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Session ID is required", r)
		return
	}

	belongs, err := agentruntime.SessionBelongsToUser(r.Context(), agentruntime.NewSQLStore(a.db), sessionID, auth.UserID)
	if err != nil || !belongs {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Session not found", r)
		return
	}

	messages, err := agentruntime.LoadSessionMessages(r.Context(), agentruntime.NewSQLStore(a.db), sessionID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed", "Could not load messages", r)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": messages, "sessionId": sessionID})
}

// handleDeleteAISession hard-deletes a chat session owned by the
// caller. ON DELETE CASCADE on ai_messages, ai_pending_actions, and
// ai_task_states cleans up the conversation tree atomically. Used by
// the 'clear chat history' affordance in the AI panel: the user
// wants to start a fresh conversation without prior context bleeding
// into model prompts.
//
// Authorization: caller must own the session (user_id match). Other
// users' sessions — including admins — are 404'd silently to avoid
// leaking session existence.
func (a *App) handleDeleteAISession(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	sessionID := r.PathValue("id")
	if sessionID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Session ID is required", r)
		return
	}

	deleted, err := agentruntime.DeleteSessionForUser(r.Context(), a.db, sessionID, auth.UserID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed", "Could not delete session", r)
		return
	}
	if !deleted {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Session not found", r)
		return
	}

	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID != "" {
		a.audit(r.Context(), &tenantID, auth.UserID, "ai.session.delete", "ai_session", sessionID, r)
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted", "id": sessionID})
}

func (a *App) buildAgentContextPack(ctx context.Context, tenantID, sessionID string, active map[string]string, userMessage ...string) orchestrator.ContextPack {
	deps := orchestrator.ContextPackBuilderDeps{
		LoadScopedExam: a.examIDFromAgentSessionScope,
		LoadMemory: func(ctx context.Context, scopeKey string) orchestrator.SessionMemory {
			return orchestrator.LoadSessionMemory(ctx, agentruntime.NewSQLStore(a.db), tenantID, sessionID, scopeKey)
		},
		LoadRecent: func(ctx context.Context, sessionID string) []orchestrator.ContextMessage {
			return a.loadAgentRecentMessages(ctx, sessionID, 50, 8000)
		},
		LoadBlueprint:         a.loadAgentBlueprintContext,
		LoadBlueprintAudit:    a.auditAgentBlueprintSlots,
		LoadRequestedSlots:    a.loadRequestedBlueprintSlots,
		IsBlueprintAuditQuery: blueprint.IsAuditRequest,
		LoadExam: func(ctx context.Context, tenantID, examID string) (orchestrator.ContextExam, []string, bool) {
			ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
			if err != nil {
				return orchestrator.ContextExam{}, nil, false
			}
			return orchestrator.ContextExamFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(ctxResp)), ctxResp.Warnings, true
		},
	}
	return orchestrator.BuildContextPack(ctx, tenantID, sessionID, active, deps, userMessage...)
}

func (a *App) examIDFromAgentSessionScope(ctx context.Context, sessionID string) (string, string) {
	if a.db == nil || orchestrator.EmptyScopedSession(sessionID) {
		return "", ""
	}
	scopeKey, err := agentruntime.LoadSessionScopeKey(ctx, agentruntime.NewSQLStore(a.db), sessionID)
	if err != nil {
		return "", ""
	}
	examID, ok := orchestrator.ExamIDFromScopeKey(scopeKey)
	if !ok {
		return "", orchestrator.ScopeKeyOrGlobal(scopeKey)
	}
	return examID, orchestrator.ScopeKeyOrGlobal(scopeKey)
}

func (a *App) loadAgentRecentMessages(ctx context.Context, sessionID string, limit, maxChars int) []orchestrator.ContextMessage {
	if !orchestrator.HasSessionStore(sessionID, a.db != nil) {
		return nil
	}
	messages, err := agentruntime.LoadRecentMessages(ctx, agentruntime.NewSQLStore(a.db), sessionID, limit)
	if err != nil {
		return nil
	}
	inputs := make([]orchestrator.RecentMessageInput, 0, len(messages))
	for _, message := range messages {
		inputs = append(inputs, orchestrator.RecentMessageInput{Role: message.Role, Content: message.Content})
	}
	return orchestrator.ContextMessagesFromRuntimeMessages(inputs, maxChars, textutil.TruncateForPrompt)
}

func (a *App) loadRequestedBlueprintSlots(ctx context.Context, tenantID, examID, message string) []orchestrator.ContextSlotSummary {
	positions := blueprint.ExtractSlotPositions(message)
	if len(positions) == 0 || !orchestrator.HasExamContextStore(examID, a.db != nil) {
		return nil
	}
	out := make([]orchestrator.ContextSlotSummary, 0, len(positions))
	for _, position := range positions {
		slot, ok := a.loadAgentBlueprintSlotSummaryByPosition(ctx, tenantID, examID, position)
		if ok {
			out = append(out, slot)
		}
	}
	return out
}

func (a *App) loadAgentBlueprintSlotSummaryByPosition(ctx context.Context, tenantID, examID string, position int) (orchestrator.ContextSlotSummary, bool) {
	slot, ok := blueprintsmodule.LoadAgentContextSlotByPosition(ctx, a.db, tenantID, examID, position)
	if !ok {
		return orchestrator.EmptyContextSlotSummary(), false
	}
	return blueprintsmodule.ContextSlotSummaryFromAgentSlot(slot), true
}

func (a *App) loadAgentBlueprintContext(ctx context.Context, tenantID, examID string) orchestrator.ContextBlueprint {
	defer func() {
		if r := recover(); r != nil {
			a.logger.Error("loadAgentBlueprintContext recovered", "panic", r)
		}
	}()
	bp := orchestrator.EmptyContextBlueprint()
	if !orchestrator.HasExamContextStore(examID, a.db != nil) {
		return bp
	}
	loaded, err := blueprintsmodule.LoadAgentBlueprintContext(ctx, a.db, tenantID, examID)
	if err != nil {
		a.logger.Error("loadAgentBlueprintContext query failed", "tenantID", tenantID, "examID", examID, "error", err)
		return bp
	}
	return orchestrator.ContextBlueprintFromSource(orchestrator.BlueprintContextSource{
		ExistingSlotCount:      loaded.ExistingSlotCount,
		ByElement:              loaded.ByElement,
		ByCognitiveLevel:       loaded.ByCognitiveLevel,
		ByQuestionType:         loaded.ByQuestionType,
		Slots:                  blueprintsmodule.ContextSlotSummariesFromAgentSlots(loaded.Slots),
		RecentMaterials:        loaded.RecentMaterials,
		RecentIndicators:       loaded.RecentIndicators,
		PotentialDuplicateHint: loaded.PotentialDuplicateHint,
	})
}

type agentExamWorkflowExecutor struct {
	app *App
}

func (e agentExamWorkflowExecutor) ExecuteAgentCreateExam(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	return e.app.executeAgentCreateExam(ctx, tenantID, userID, args)
}

func (e agentExamWorkflowExecutor) ExecuteAgentEditExam(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	return e.app.executeAgentEditExam(ctx, tenantID, userID, args)
}

func (e agentExamWorkflowExecutor) ExecuteAgentCreateExamSection(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	return e.app.executeAgentCreateExamSection(ctx, tenantID, userID, args)
}

func (a *App) executeAgentWorkflow(ctx context.Context, tenantID, userID string, workflow orchestrator.Workflow, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	switch workflow {
	case orchestrator.WorkflowCreateExam, orchestrator.WorkflowEditExam, orchestrator.WorkflowCreateExamSection:
		result, handled, err := examsmodule.ExecuteAgentWorkflow(ctx, agentExamWorkflowExecutor{app: a}, tenantID, userID, workflow, args)
		if handled || err != nil {
			return result, err
		}
	case orchestrator.WorkflowCreateBlueprintSlots, orchestrator.WorkflowEditBlueprintSlot, orchestrator.WorkflowEditBlueprintSlots:
		result, handled, err := blueprintsmodule.ExecuteAgentWorkflow(ctx, a.blueprintAgentWorkflowService(), tenantID, userID, workflow, args)
		if handled || err != nil {
			return result, err
		}
	default:
		return orchestrator.WorkflowResult{}, orchestrator.UnsupportedWorkflowError(workflow)
	}
	return orchestrator.WorkflowResult{}, orchestrator.UnsupportedWorkflowError(workflow)
}

func (a *App) createAgentProposal(r *http.Request, tenantID, userID, sessionID string, workflow orchestrator.Workflow, args json.RawMessage, preview string) (string, error) {
	return agentruntime.CreateProposal(r.Context(), agentruntime.NewSQLStore(a.db), agentruntime.CreateProposalInput{TenantID: tenantID, UserID: userID, SessionID: sessionID, Workflow: string(workflow), Args: args, Preview: preview})
}

func (a *App) handleAgentConfirm(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	var req struct {
		ProposalID string `json:"proposalId"`
	}
	if err := readJSON(r, &req); err != nil || req.ProposalID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "proposalId is required", r)
		return
	}
	proposal, err := agentruntime.LoadProposalForUser(r.Context(), agentruntime.NewSQLStore(a.db), req.ProposalID, auth.UserID)
	if err == sql.ErrNoRows {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Proposal not found", r)
		return
	}
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed", "Could not load proposal", r)
		return
	}
	if !orchestrator.ProposalIsPending(proposal.Status) {
		writeErrorJSON(w, http.StatusConflict, "already_processed", "This proposal has already been processed", r)
		return
	}
	if orchestrator.ProposalExpired(time.Now(), proposal.ExpiresAt) {
		_ = agentruntime.MarkExpired(r.Context(), a.db, req.ProposalID)
		writeErrorJSON(w, http.StatusGone, "expired", "This proposal has expired", r)
		return
	}
	result, err := a.executeAgentWorkflow(r.Context(), proposal.TenantID, auth.UserID, orchestrator.Workflow(proposal.Workflow), proposal.Args)
	if err != nil {
		b := orchestrator.ProposalExecutionErrorJSON(err)
		_ = agentruntime.MarkFailed(r.Context(), a.db, req.ProposalID, err.Error(), b)
		writeErrorJSON(w, http.StatusInternalServerError, "execution_failed", "Could not execute proposal", r)
		return
	}
	resultJSON := orchestrator.ProposalResultJSON(result)
	_ = agentruntime.MarkConfirmed(r.Context(), a.db, req.ProposalID, resultJSON)
	writeJSON(w, http.StatusOK, orchestrator.ProposalConfirmResult(result))
}

func (a *App) tryConfirmLatestAgentProposalFromChat(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID, message string) bool {
	if !orchestrator.IsProposalConfirmationMessage(message) {
		return false
	}
	proposal, err := agentruntime.LoadLatestPendingProposal(r.Context(), agentruntime.NewSQLStore(a.db), tenantID, userID, sessionID)
	if err == sql.ErrNoRows {
		return false
	}
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed", "Could not load pending proposal", r)
		return true
	}
	if orchestrator.ProposalExpired(time.Now(), proposal.ExpiresAt) {
		_ = agentruntime.MarkExpired(r.Context(), a.db, proposal.ID)
		writeErrorJSON(w, http.StatusGone, "expired", "This proposal has expired", r)
		return true
	}
	if fields := a.pendingBlueprintCreateSlotsProposalFields(r, tenantID, userID, orchestrator.Workflow(proposal.Workflow), proposal.Args); orchestrator.HasProposalValidationFields(fields) {
		content := a.blueprintProposalValidationContent(r, tenantID, userID, fields)
		b := orchestrator.ProposalValidationJSON(fields)
		_ = agentruntime.MarkFailed(r.Context(), a.db, proposal.ID, orchestrator.ProposalValidationFailedReason(), b)
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, orchestrator.ProposalValidationChatResponse(content, sessionID, fields))
		return true
	}
	result, err := a.executeAgentWorkflow(r.Context(), tenantID, userID, orchestrator.Workflow(proposal.Workflow), proposal.Args)
	if err != nil {
		b := orchestrator.ProposalExecutionErrorJSON(err)
		_ = agentruntime.MarkFailed(r.Context(), a.db, proposal.ID, err.Error(), b)
		writeErrorJSON(w, http.StatusInternalServerError, "execution_failed", "Could not execute proposal", r)
		return true
	}
	resultJSON := orchestrator.ProposalResultJSON(result)
	_ = agentruntime.MarkConfirmed(r.Context(), a.db, proposal.ID, resultJSON)
	content := orchestrator.SummarizeProposalResult(result)
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
	writeJSON(w, http.StatusOK, orchestrator.ConfirmedProposalChatResponse(content, sessionID, result))
	return true
}

func (a *App) pendingBlueprintCreateSlotsProposalFields(r *http.Request, tenantID, userID string, workflow orchestrator.Workflow, raw json.RawMessage) map[string]string {
	return orchestrator.ValidatePendingProposalFields(workflow, raw, func(raw []byte) map[string]string {
		return a.blueprintAgentWorkflowService().ValidateCreateBlueprintSlotsRaw(r.Context(), tenantID, userID, raw)
	})
}

func (a *App) blueprintProposalValidationContent(r *http.Request, tenantID, userID string, fields map[string]string) string {
	msg := a.askLLMForMessage(r.Context(), tenantID, userID, orchestrator.ProposalValidationPrompt(), orchestrator.ProposalValidationUserContext(fields))
	return orchestrator.ProposalValidationMessageOrFallback(msg, fields)
}

func (a *App) handleAgentCancel(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	var req struct {
		ProposalID string `json:"proposalId"`
	}
	if err := readJSON(r, &req); err != nil || req.ProposalID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "proposalId is required", r)
		return
	}
	_ = agentruntime.CancelPendingForUser(r.Context(), a.db, req.ProposalID, auth.UserID)
	writeJSON(w, http.StatusOK, orchestrator.ProposalCancelResult())
}

func (a *App) extractAgentIntent(ctx context.Context, tenantID, userID string, roles []string, sessionID string, req aiChatRequest) (orchestrator.IntentResponse, error) {
	prompt := orchestrator.BuildIntentExtractorPrompt(orchestrator.IntentExtractorPromptInput{
		SubjectsJSON:     a.agentSubjectCatalog(ctx, tenantID),
		ActiveEntities:   req.Shadow.ActiveEntities,
		AgentContextPack: orchestrator.MustJSON(a.buildAgentContextPack(ctx, tenantID, sessionID, req.Shadow.ActiveEntities, req.Message)),
	})
	messages := []ai.Message{{Role: "system", Content: prompt}, {Role: "user", Content: req.Message}}
	provider, providerErr := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, Roles: roles, EffectiveTenantID: &tenantID}, tenantID)
	if providerErr != nil {
		return orchestrator.IntentResponse{}, providerErr
	}
	resp, err := a.callLLMWithProvider(ctx, provider, messages)
	if err != nil {
		return orchestrator.IntentResponse{}, err
	}
	if len(resp.Choices) == 0 {
		return orchestrator.IntentResponse{}, orchestrator.EmptyIntentResponseError()
	}
	content := orchestrator.ExtractJSONObject(resp.Choices[0].Message.Content)
	var out orchestrator.IntentResponse
	if err := orchestrator.DecodeJSONBytes([]byte(content), &out); err != nil {
		return orchestrator.IntentResponse{}, err
	}
	if orchestrator.EmptyJSONArgsNeeded(out.Args) {
		out.Args = orchestrator.EmptyJSONArgs()
	}
	return out, nil
}

func (a *App) agentSubjectCatalog(ctx context.Context, tenantID string) string {
	rows, err := subjectsmodule.ListSubjectNames(ctx, subjectsmodule.NewSQLQueryer(a.db), tenantID, 50)
	if err != nil {
		return orchestrator.EmptySubjectCatalogJSON()
	}
	return orchestrator.SubjectCatalogJSON(rows)
}

func (a *App) tryCreateAgentProposalFromIntent(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID string, req aiChatRequest) bool {
	lower := orchestrator.LowerMessage(req.Message)

	if orchestrator.IsExamDeleteIntent(lower) {
		content := a.askLLMForErrorMessage(r.Context(), tenantID, userID, orchestrator.ExamDeleteDeniedSituation(), orchestrator.ExamDeleteDeniedFallback())
		if content == "" {
			content = orchestrator.ExamDeleteDeniedMessage()
		}
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, orchestrator.AssistantChatResponse(content, sessionID))
		return true
	}
	isBlueprintPage := orchestrator.IsBlueprintPage(req.Shadow.Route, req.Shadow.ActiveEntities)
	if isBlueprintPage && orchestrator.ContainsDeleteWord(lower) {
		content := orchestrator.BlueprintSlotDeleteDeniedMessage()
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, orchestrator.AssistantChatResponse(content, sessionID))
		return true
	}
	if isBlueprintPage && (orchestrator.ClassifyShortReply(lower) == "affirm" || blueprint.IsDraftSaveRequest(lower)) {
		return false
	}
	auth := AuthFromContext(r.Context())
	roles := []string{}
	if auth != nil {
		roles = auth.Roles
	}
	classification, classErr := a.classifyAgentTurn(r.Context(), tenantID, userID, roles, sessionID, req)
	if classErr != nil {
		a.logger.Error("agent turn classification failed", "error", classErr)
		if isBlueprintPage && blueprint.IsExplicitProposalFallbackCommand(lower) {
			return false
		}
		if !orchestrator.IsExamMutationCandidate(lower) {
			return false
		}
	} else if orchestrator.IsPlanRequestMode(classification.Mode) {
		return false
	} else if !orchestrator.IsProposalRequestMode(classification.Mode) {
		return false
	} else if orchestrator.Workflow(classification.Workflow) == "" && isBlueprintPage {
		return false
	} else if orchestrator.Workflow(classification.Workflow) == orchestrator.WorkflowCreateBlueprintSlots {
		return false
	} else if orchestrator.HasClassifierArgs(classification.Args) {
		intent := orchestrator.IntentFromClassification(classification.Workflow, classification.Args)
		return a.createAgentProposalFromIntentResponse(w, r, tenantID, userID, sessionID, req, intent)
	}
	intent, err := a.extractAgentIntent(r.Context(), tenantID, userID, roles, sessionID, req)
	if err != nil {
		if !orchestrator.ShouldFallbackToExamIntent(err, lower) {
			return false
		}
		if fallback, ok := examsmodule.BuildAgentFallbackCreateExamIntent(r.Context(), agentruntime.NewSQLStore(a.db), subjectsmodule.NewSQLQueryer(a.db), examsmodule.AgentFallbackIntentInput{TenantID: tenantID, SessionID: sessionID, Message: req.Message}); ok {
			intent = orchestrator.FallbackIntentResponse(fallback.Intent, fallback.Workflow, fallback.RawArgs)
		} else {
			return false
		}
	} else if orchestrator.ShouldReplaceDiscussionWithFallback(orchestrator.IntentResponseFromRaw(intent.Intent, intent.Workflow, intent.Args), lower, a.genericAgentCreateExamIntent(intent)) {
		if fallback, ok := examsmodule.BuildAgentFallbackCreateExamIntent(r.Context(), agentruntime.NewSQLStore(a.db), subjectsmodule.NewSQLQueryer(a.db), examsmodule.AgentFallbackIntentInput{TenantID: tenantID, SessionID: sessionID, Message: req.Message}); ok {
			intent = orchestrator.FallbackIntentResponse(fallback.Intent, fallback.Workflow, fallback.RawArgs)
		}
	}
	return a.createAgentProposalFromIntentResponse(w, r, tenantID, userID, sessionID, req, intent)
}

func (a *App) createAgentProposalFromIntentResponse(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID string, req aiChatRequest, intent orchestrator.IntentResponse) bool {
	workflow := orchestrator.WorkflowFromIntent(intent.Intent, intent.Workflow)
	if !orchestrator.IsExamProposalWorkflow(workflow) {
		return false
	}
	if orchestrator.IntentResponseHasMissingFields(orchestrator.IntentResponseFromMissingFields(intent.MissingFields)) {
		content := a.askLLMForErrorMessage(r.Context(), tenantID, userID, orchestrator.MissingFieldsSituation(), orchestrator.MissingFieldsDetail(intent.MissingFields))
		if content == "" {
			content = orchestrator.MissingFieldsMessage(intent.MissingFields)
		}
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, orchestrator.AssistantChatResponse(content, sessionID))
		return true
	}
	var cleanArgs []byte
	var preview string
	if workflow == orchestrator.WorkflowCreateExam {
		args, err := examagent.DecodeCreateArgs(intent.Args)
		if err != nil {
			return false
		}
		args.ExamType = orchestrator.NormalizeCreateExamType(args.ExamType)
		if fields := a.validateAgentCreateExamArgs(r.Context(), tenantID, args); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return true
		}
		cleanArgs, _ = examagent.EncodeCreateArgs(args)
		preview = a.buildAgentCreateExamPreview(args)
	} else if workflow == orchestrator.WorkflowEditExam {
		args, err := examagent.DecodeEditArgs(intent.Args)
		if err != nil {
			return false
		}
		args.ExamID = orchestrator.NormalizeWorkflowEntityID(args.ExamID, orchestrator.ActiveExamEntityID(req.Shadow.ActiveEntities))
		if fields := a.validateAgentEditExamArgs(r.Context(), tenantID, userID, args); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return true
		}
		cleanArgs, _ = examagent.EncodeEditArgs(args)
		preview = a.buildAgentEditExamPreview(r.Context(), tenantID, args)
	} else {
		args, err := examagent.DecodeCreateSectionArgs(intent.Args)
		if err != nil {
			return false
		}
		args.ExamID = orchestrator.NormalizeWorkflowEntityID(args.ExamID, orchestrator.ActiveExamEntityID(req.Shadow.ActiveEntities))
		if fields := a.validateAgentCreateExamSectionArgs(r.Context(), tenantID, userID, args); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return true
		}
		cleanArgs, _ = examagent.EncodeCreateSectionArgs(args)
		preview = a.buildAgentCreateExamSectionPreview(r.Context(), tenantID, args)
	}
	proposalID, err := a.createAgentProposal(r, tenantID, userID, sessionID, workflow, cleanArgs, preview)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "proposal_failed", "Could not create proposal", r)
		return true
	}
	content := preview
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
	writeJSON(w, http.StatusOK, orchestrator.ProposalCreatedChatResponse(content, sessionID, proposalID, workflow, preview))
	return true
}

func (a *App) genericAgentCreateExamIntent(intent orchestrator.IntentResponse) bool {
	if intent.Intent != string(orchestrator.WorkflowCreateExam) && intent.Workflow != string(orchestrator.WorkflowCreateExam) {
		return false
	}
	args, err := examagent.DecodeGenericCreateArgs(intent.Args)
	if err != nil {
		return false
	}
	return orchestrator.IsGenericCreateExamIntent(intent.Intent, intent.Workflow, args.Title)
}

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
	var req agentruntime.ProviderSettingsRequest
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
	settings, err := agentruntime.PatchUserAISettingsEnabled(r.Context(), agentruntime.NewSQLStore(a.db), auth.UserID, *req.Enabled)
	if err != nil {
		a.logger.Error("patch user ai settings failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "ai_settings_failed", "Could not update AI settings", r)
		return
	}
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
	var req agentruntime.ProviderSettingsRequest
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
	settings, err := agentruntime.PatchTenantAISettingsEnabled(r.Context(), agentruntime.NewSQLStore(a.db), tenantID, auth.UserID, *req.Enabled)
	if err != nil {
		a.logger.Error("patch tenant ai settings failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "ai_settings_failed", "Could not update tenant AI settings", r)
		return
	}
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
		writeJSON(w, http.StatusOK, ai.DefaultEnvironmentProviderModels())
		return
	}
	models := provider.Models
	if len(models) == 0 && provider.DefaultModel != "" {
		models = []ai.ModelInfo{{ID: provider.DefaultModel}}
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

func (a *App) loadUserAISettings(ctx context.Context, userID string) (agentruntime.ProviderSettingsResponse, error) {
	return agentruntime.LoadUserAISettings(ctx, agentruntime.NewSQLStore(a.db), userID)
}

func (a *App) loadTenantAISettings(ctx context.Context, tenantID string) (agentruntime.ProviderSettingsResponse, error) {
	return agentruntime.LoadTenantAISettings(ctx, agentruntime.NewSQLStore(a.db), tenantID)
}

func (a *App) saveUserAISettings(ctx context.Context, auth *AuthContext, req agentruntime.ProviderSettingsRequest) (agentruntime.ProviderSettingsResponse, map[string]string, error) {
	tenantID := ""
	if auth.EffectiveTenantID != nil {
		tenantID = *auth.EffectiveTenantID
	}
	return agentruntime.SaveUserAISettings(ctx, agentruntime.NewSQLStore(a.db), agentruntime.SaveUserAISettingsInput{UserID: auth.UserID, EffectiveTenantID: tenantID, Request: req, Encrypt: a.encryptAIKey, Decrypt: a.decryptAIKey, FetchModels: ai.FetchModels})
}

func (a *App) saveTenantAISettings(ctx context.Context, auth *AuthContext, tenantID string, req agentruntime.ProviderSettingsRequest) (agentruntime.ProviderSettingsResponse, map[string]string, error) {
	return agentruntime.SaveTenantAISettings(ctx, agentruntime.NewSQLStore(a.db), agentruntime.SaveTenantAISettingsInput{TenantID: tenantID, UserID: auth.UserID, Request: req, Encrypt: a.encryptAIKey, Decrypt: a.decryptAIKey, FetchModels: ai.FetchModels})
}

func (a *App) resolveAIProvider(ctx context.Context, auth *AuthContext, tenantID string) (ai.Provider, error) {
	if auth != nil && auth.UserID != "" {
		if provider, ok := agentruntime.ResolveUserAIProvider(ctx, agentruntime.NewSQLStore(a.db), auth.UserID, a.decryptAIKey); ok {
			return provider, nil
		}
	}
	if tenantID != "" && auth != nil {
		if provider, ok := agentruntime.ResolveTenantAIProvider(ctx, agentruntime.NewSQLStore(a.db), tenantID, auth.Roles, a.decryptAIKey); ok {
			return provider, nil
		}
	}
	return ai.ResolveEnvironmentProvider()
}

func (a *App) callLLMWithProvider(ctx context.Context, provider ai.Provider, messages []ai.Message) (*ai.Response, error) {
	return ai.Chat(ctx, provider, messages)
}

func (a *App) callLLMWithProviderOptions(ctx context.Context, provider ai.Provider, messages []ai.Message, temperature float64, maxTokens int, extra map[string]any) (*ai.Response, error) {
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

// From blueprint_agent_audit_store.go
func (a *App) auditAgentBlueprintSlots(ctx context.Context, tenantID, examID string) orchestrator.ContextBlueprintAudit {
	audit := orchestrator.ContextBlueprintAudit{Source: "db", TopIssues: []orchestrator.ContextBlueprintIssue{}}
	if !orchestrator.HasExamContextStore(examID, a.db != nil) {
		return audit
	}
	validElements := map[string]bool{}
	if ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID); err == nil {
		for _, el := range ctxResp.Elements {
			name := orchestrator.NormalizeLookupKey(el.Name)
			if name != "" {
				validElements[name] = true
			}
		}
	}
	loaded := blueprintsmodule.AuditAgentBlueprintSlots(ctx, a.db, tenantID, examID, validElements)
	audit.TotalSlots = loaded.TotalSlots
	for _, issue := range loaded.TopIssues {
		audit.TopIssues = append(audit.TopIssues, orchestrator.ContextBlueprintIssueFromSource(orchestrator.BlueprintAuditIssueSource{
			Severity: issue.Severity, Code: issue.Code, Field: issue.Field, Positions: issue.Positions, Message: issue.Message,
		}))
	}
	return audit
}

// From agent_turn_classifier.go
func (a *App) classifyAgentTurn(ctx context.Context, tenantID, userID string, roles []string, sessionID string, req aiChatRequest) (orchestrator.TurnClassification, error) {
	prompt := a.agentTurnClassifierPrompt(ctx, tenantID, sessionID, req)
	provider, err := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, Roles: roles, EffectiveTenantID: &tenantID}, tenantID)
	if err != nil {
		return orchestrator.TurnClassification{}, err
	}
	resp, err := a.callLLMWithProviderOptions(ctx, provider, []ai.Message{{Role: "system", Content: prompt}, {Role: "user", Content: req.Message}}, 0.1, 900, orchestrator.ClassifierResponseFormatOption())
	if err != nil {
		return orchestrator.TurnClassification{}, err
	}
	if len(resp.Choices) == 0 {
		return orchestrator.TurnClassification{}, orchestrator.EmptyClassifierResponseError()
	}
	return orchestrator.ParseTurnClassification(resp.Choices[0].Message.Content)
}

func (a *App) agentTurnClassifierPrompt(ctx context.Context, tenantID, sessionID string, req aiChatRequest) string {
	input := orchestrator.ClassifierPromptInput{
		Route:            req.Shadow.Route,
		ActiveEntities:   req.Shadow.ActiveEntities,
		AgentContextPack: orchestrator.MustJSON(a.buildAgentContextPack(ctx, tenantID, sessionID, req.Shadow.ActiveEntities, req.Message)),
	}
	if examID := orchestrator.ActiveExamID(req.Shadow.ActiveEntities); examID != "" {
		ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
		if err == nil {
			input = orchestrator.ClassifierPromptInputWithExamCurriculum(input, orchestrator.ExamCurriculumInputFromModule(ctxResp))
		}
	}
	return orchestrator.BuildTurnClassifierPrompt(input)
}

// From agent_llm_helpers.go
// askLLMForMessage is a lightweight LLM call for generating short contextual messages.
// Used when backend needs to communicate with user but must NOT author the message itself.
// Returns the LLM-generated message or a minimal fallback if LLM fails.
func (a *App) askLLMForMessage(ctx context.Context, tenantID, userID, prompt, userContext string) string {
	provider, err := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, EffectiveTenantID: &tenantID}, tenantID)
	if err != nil {
		return ""
	}
	messages := []ai.Message{
		{Role: "system", Content: prompt},
		{Role: "user", Content: userContext},
	}
	resp, err := a.callLLMWithProviderOptions(ctx, provider, messages, 0.3, 500, nil)
	if err != nil || len(resp.Choices) == 0 {
		return ""
	}
	out := orchestrator.TrimmedLLMContent(resp.Choices[0].Message.Content)
	if out == "" {
		return ""
	}
	return out
}

// askLLMForErrorMessage generates a user-facing error/helpful message when an operation fails.
func (a *App) askLLMForErrorMessage(ctx context.Context, tenantID, userID, situation, detail string) string {
	msg := a.askLLMForMessage(ctx, tenantID, userID, orchestrator.ErrorMessagePrompt(), orchestrator.ErrorMessageUserContext(situation, detail))
	if msg == "" {
		return orchestrator.EmptyLLMMessageFallback(orchestrator.ErrorMessageFallback(situation))
	}
	return msg
}

func (a *App) validateAgentCreateExamArgs(ctx context.Context, tenantID string, args examagent.CreateArgs) map[string]string {
	return examagent.ValidateCreateArgs(ctx, a.db, tenantID, args, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	})
}

func validAgentExamType(v string) bool {
	return examagent.ValidExamType(v)
}

func (a *App) buildAgentCreateExamPreview(args examagent.CreateArgs) string {
	return examagent.BuildCreatePreview(args)
}

func (a *App) executeAgentCreateExam(ctx context.Context, tenantID, userID string, raw json.RawMessage) (orchestrator.WorkflowResult, error) {
	var args examagent.CreateArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	created, err := examagent.ExecuteCreate(ctx, a.db, a.db, tenantID, userID, args)
	if err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	return orchestrator.WorkflowResult{Workflow: orchestrator.WorkflowCreateExam, Data: map[string]any{
		"examId":           created.ExamID,
		"defaultSectionId": created.DefaultSectionID,
		"blueprintId":      created.BlueprintID,
		"usesKisiKisi":     created.UsesKisiKisi,
		"status":           "draft",
		"redirectUrl":      "/app/exams/" + created.ExamID,
	}}, nil
}

func (a *App) validateAgentEditExamArgs(ctx context.Context, tenantID, userID string, args examagent.EditArgs) map[string]string {
	return examagent.ValidateEditArgs(ctx, a.db, tenantID, userID, args, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	})
}

func agentEditExamHasChanges(args examagent.EditArgs) bool {
	return examagent.EditHasChanges(args)
}

func (a *App) buildAgentEditExamPreview(ctx context.Context, tenantID string, args examagent.EditArgs) string {
	return examagent.BuildEditPreview(ctx, a.db, tenantID, args)
}

func (a *App) executeAgentEditExam(ctx context.Context, tenantID, userID string, raw json.RawMessage) (orchestrator.WorkflowResult, error) {
	var args examagent.EditArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	result, err := examagent.ExecuteEdit(ctx, a.db, a.db, tenantID, userID, args)
	if err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	return orchestrator.WorkflowResult{Workflow: orchestrator.WorkflowEditExam, Data: map[string]any{"examId": result.ExamID, "status": "updated", "blueprintId": result.BlueprintID}}, nil
}

func (a *App) validateAgentCreateExamSectionArgs(ctx context.Context, tenantID, userID string, args examagent.CreateSectionArgs) map[string]string {
	return examagent.ValidateCreateSectionArgs(ctx, tenantID, userID, args, a.agentCanWriteExam)
}

func (a *App) buildAgentCreateExamSectionPreview(ctx context.Context, tenantID string, args examagent.CreateSectionArgs) string {
	return examagent.BuildCreateSectionPreview(ctx, a.db, tenantID, args)
}

func (a *App) agentCanWriteExam(ctx context.Context, tenantID, userID, examID string) bool {
	auth := &AuthContext{EffectiveTenantID: &tenantID, UserID: userID}
	access, err := a.resolveExamAccess(ctx, tenantID, auth, examID)
	return err == nil && access.CanWrite
}

func (a *App) executeAgentCreateExamSection(ctx context.Context, tenantID, userID string, raw json.RawMessage) (orchestrator.WorkflowResult, error) {
	var args examagent.CreateSectionArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	result, err := examagent.ExecuteCreateSection(ctx, a.db, tenantID, userID, args, a.agentCanWriteExam)
	if err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	return orchestrator.WorkflowResult{Workflow: orchestrator.WorkflowCreateExamSection, Data: map[string]any{
		"examId":      result.ExamID,
		"sectionId":   result.SectionID,
		"title":       result.Title,
		"status":      "created",
		"redirectUrl": fmt.Sprintf("/app/exams/%s", result.ExamID),
	}}, nil
}

// From blueprint_agent_workflow_service.go
func (a *App) blueprintAgentWorkflowService() blueprintsmodule.AgentWorkflowService {
	return blueprintsmodule.AgentWorkflowService{
		DB: a.db,
		CanWriteExam: func(ctx context.Context, tenantID, userID, examID string) bool {
			return a.agentCanWriteExam(ctx, tenantID, userID, examID)
		},
		ValidateSlot: func(ctx context.Context, tenantID string, payload blueprintdomain.SlotPayload) map[string]string {
			return blueprintsmodule.ValidateTenantKisiKisiPayload(ctx, a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
				return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
			}, tenantID, payload)
		},
	}
}

func toBlueprintModuleCreateSlotsArgs(args agentCreateBlueprintSlotsArgs) blueprintsmodule.AgentCreateBlueprintSlotsArgs {
	return blueprintsmodule.AgentCreateBlueprintSlotsArgs{
		ExamID:      args.ExamID,
		Topic:       args.Topic,
		Slots:       args.Slots,
		Warnings:    args.Warnings,
		CPStatus:    args.CPStatus,
		CPSource:    args.CPSource,
		Confirmable: args.Confirmable,
	}
}

func fromBlueprintModuleCreateSlotsArgs(args blueprintsmodule.AgentCreateBlueprintSlotsArgs) agentCreateBlueprintSlotsArgs {
	return agentCreateBlueprintSlotsArgs{
		ExamID:      args.ExamID,
		Topic:       args.Topic,
		Slots:       args.Slots,
		Warnings:    args.Warnings,
		CPStatus:    args.CPStatus,
		CPSource:    args.CPSource,
		Confirmable: args.Confirmable,
	}
}

func toBlueprintModuleEditSlotArgs(args agentEditBlueprintSlotArgs) blueprintsmodule.AgentEditBlueprintSlotArgs {
	return blueprintsmodule.AgentEditBlueprintSlotArgs{
		SlotID:      args.SlotID,
		Instruction: args.Instruction,
		Before:      toDomainSlotPayload(args.Before),
		After:       toDomainSlotPayload(args.After),
	}
}

type blueprintAgentStoreAdapter struct {
	app *App
}

func (s blueprintAgentStoreAdapter) LoadContext(ctx context.Context, req blueprint.Request) (blueprint.Context, error) {
	pack := s.app.buildAgentContextPack(ctx, req.TenantID, req.SessionID, map[string]string{"examId": req.ExamID}, req.Message)
	bpCtx := orchestrator.BlueprintAgentContextFromPack(pack)
	if req.ExamID != "" {
		if curr, err := s.app.ensureExamCurriculumContext(ctx, req.TenantID, req.ExamID); err == nil {
			bpCtx.Curriculum = orchestrator.BlueprintCurriculumFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(curr))
		}
	}
	return bpCtx, nil
}

func (s blueprintAgentStoreAdapter) LoadAuditFacts(ctx context.Context, tenantID, examID string) (blueprint.AuditFacts, error) {
	return orchestrator.BlueprintAuditFactsFromContext(s.app.auditAgentBlueprintSlots(ctx, tenantID, examID)), nil
}

func (s blueprintAgentStoreAdapter) LoadDraftLedger(ctx context.Context, sessionID, examID string) (blueprint.DraftLedger, error) {
	mem := orchestrator.LoadSessionMemory(ctx, agentruntime.NewSQLStore(s.app.db), "", sessionID, blueprint.DraftLedgerScopeKey(examID))
	return blueprint.EnsureDraftLedgerVersion(mem.BlueprintDraftLedger), nil
}

func (s blueprintAgentStoreAdapter) LoadSlotsByPosition(ctx context.Context, tenantID, examID string, positions []int) ([]blueprint.SlotSummary, error) {
	rows, err := blueprintsmodule.LoadAgentSlotPayloadsByPosition(ctx, s.app.db, tenantID, examID, positions)
	if err != nil {
		return nil, err
	}
	return blueprint.SlotSummariesFromPayloads(rows, func(row blueprintsmodule.AgentSlotPayloadRow) blueprint.SlotSummary {
		return slotPayloadSummary(row.ID, row.Position, fromDomainSlotPayload(row.Payload))
	}), nil
}

func (s blueprintAgentStoreAdapter) BuildSlotEdits(ctx context.Context, req blueprint.Request, slots []blueprint.SlotSummary) ([]blueprint.SlotEdit, error) {
	return blueprint.SlotEditsFromSlots(slots, func(slot blueprint.SlotSummary) (blueprint.SlotEdit, error) {
		before := slotPayloadFromSummary(slot)
		after, handled := s.app.buildDeterministicBlueprintSlotRepair(ctx, req.TenantID, req.ExamID, req.Message, before)
		var err error
		if !handled {
			after, err = s.app.generateBlueprintSlotEditDraft(ctx, req.TenantID, req.UserID, slot.ID, req.Message, before)
		}
		if err != nil {
			return blueprint.SlotEdit{}, err
		}
		merged := fromDomainSlotPayload(blueprintdomain.MergeSlotPayload(toDomainSlotPayload(before), toDomainSlotPayload(after)))
		merged = s.app.repairBlueprintSlotEditPayload(ctx, req.TenantID, req.ExamID, merged)
		if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(ctx, s.app.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
			return tenancymodule.LoadTenantEducationProfile(ctx, s.app.db, tenantID)
		}, req.TenantID, toDomainSlotPayload(merged)); len(errs) > 0 {
			return blueprint.SlotEdit{}, orchestrator.InvalidBlueprintSlotEditError(orchestrator.MustJSON(errs))
		}
		diff := orchestrator.BuildSlotEditDiff(slotPayloadComparableInputFromApp(before), slotPayloadComparableInputFromApp(merged))
		return blueprint.NewSlotEdit(slot.ID, slot, blueprintDraftFromSlotPayload(slot.Position, merged), orchestrator.BlueprintDiffsFromSlotEditDiff(diff)), nil
	})
}

func (s blueprintAgentStoreAdapter) SaveDraftEntry(ctx context.Context, entry blueprint.DraftEntry) error {
	if entry.SessionID == "" {
		return nil
	}
	scopeKey := blueprint.DraftLedgerScopeKey(entry.ExamID)
	mem := orchestrator.LoadSessionMemory(ctx, agentruntime.NewSQLStore(s.app.db), "", entry.SessionID, scopeKey)
	mem.BlueprintDraftLedger = blueprint.AppendDraftEntryWithDefaultLimit(mem.BlueprintDraftLedger, entry)
	orchestrator.SaveSessionMemory(ctx, s.app.db, "", entry.SessionID, scopeKey, mem)
	return nil
}

func (s blueprintAgentStoreAdapter) CreateProposal(ctx context.Context, req blueprint.Request, plan blueprint.ProposalPlan) (blueprint.ProposalRef, error) {
	if err := blueprint.ValidateCreateOrEditProposalPlan(plan); err != nil {
		return blueprint.ProposalRef{}, err
	}
	if blueprint.IsEditProposalWorkflow(plan.Workflow) {
		return s.createEditBlueprintSlotsProposal(ctx, req, plan)
	}
	if !blueprint.IsCreateProposalWorkflow(plan.Workflow) {
		return blueprint.ProposalRef{}, orchestrator.UnwiredBlueprintProposalWorkflowError(plan.Workflow)
	}
	topic, confirmable, slots := blueprint.NewCreateSlotsProposalArgs(req.ExamID, plan.Slots, orchestrator.BlueprintSlotDraftsFromAgentSlots)
	args := agentCreateBlueprintSlotsArgs{ExamID: req.ExamID, Topic: topic, Slots: slots, Confirmable: confirmable}
	return blueprint.CreateSlotsProposal(ctx, blueprint.CreateSlotsProposalInput[agentCreateBlueprintSlotsArgs]{Request: req, Plan: plan, InitialArgs: args}, s.createSlotsProposalDeps(req))
}

func (s blueprintAgentStoreAdapter) createSlotsProposalDeps(req blueprint.Request) blueprint.CreateSlotsProposalDeps[agentCreateBlueprintSlotsArgs] {
	service := s.app.blueprintAgentWorkflowService()
	return blueprint.CreateSlotsProposalDeps[agentCreateBlueprintSlotsArgs]{
		Workflow: string(orchestrator.WorkflowCreateBlueprintSlots),
		ApplyCurriculum: func(ctx context.Context, args agentCreateBlueprintSlotsArgs) (agentCreateBlueprintSlotsArgs, error) {
			if curr, err := s.app.ensureExamCurriculumContext(ctx, req.TenantID, req.ExamID); err == nil {
				args.Slots = blueprint.RepairLegacySlotDrafts(args.Slots, orchestrator.BlueprintCurriculumFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(curr)))
				args = blueprint.ApplyCreateSlotsCurriculum(args, curr.Status, curr.Source, curr.Warnings, func(args agentCreateBlueprintSlotsArgs, status, source string, warnings []string) agentCreateBlueprintSlotsArgs {
					args.CPStatus = status
					args.CPSource = source
					args.Warnings = append(args.Warnings, warnings...)
					return args
				})
			}
			return args, nil
		},
		Prepare: func(ctx context.Context, args agentCreateBlueprintSlotsArgs) (agentCreateBlueprintSlotsArgs, map[string]string, error) {
			moduleArgs := service.AppendCreateBlueprintSlotQualityWarnings(toBlueprintModuleCreateSlotsArgs(args))
			fields := service.ValidateCreateBlueprintSlots(ctx, req.TenantID, req.UserID, moduleArgs)
			return fromBlueprintModuleCreateSlotsArgs(moduleArgs), fields, nil
		},
		Encode: func(args agentCreateBlueprintSlotsArgs) ([]byte, error) {
			return blueprintsmodule.EncodeAgentCreateBlueprintSlotsArgs(toBlueprintModuleCreateSlotsArgs(args))
		},
		Preview: func(ctx context.Context, args agentCreateBlueprintSlotsArgs) string {
			return service.BuildCreateBlueprintSlotsPreview(ctx, req.TenantID, toBlueprintModuleCreateSlotsArgs(args))
		},
		Persist: s.persistBlueprintProposal,
		InvalidFields: func(fields map[string]string) error {
			return orchestrator.InvalidBlueprintProposalError(orchestrator.MustJSON(fields))
		},
	}
}

type blueprintAgentLLMAdapter struct {
	app      *App
	tenantID string
	userID   string
	roles    []string
}

func (l blueprintAgentLLMAdapter) Complete(ctx context.Context, req blueprint.LLMRequest) (blueprint.LLMResponse, error) {
	provider, err := l.app.resolveAIProvider(ctx, &AuthContext{UserID: l.userID, Roles: l.roles, EffectiveTenantID: &l.tenantID}, l.tenantID)
	if err != nil {
		return blueprint.LLMResponse{}, err
	}
	messages := blueprint.LLMMessages(req)
	temperature, maxTokens, extra := blueprint.TextCompletionOptions()
	resp, err := l.app.callLLMWithProviderOptions(ctx, provider, messages, temperature, maxTokens, extra)
	if err != nil {
		return blueprint.LLMResponse{}, err
	}
	llmResp, ok := blueprint.LLMResponseFromAI(resp)
	if !ok {
		return blueprint.LLMResponse{}, orchestrator.EmptyLLMResponseError()
	}
	return llmResp, nil
}

func (l blueprintAgentLLMAdapter) CompleteJSON(ctx context.Context, req blueprint.LLMRequest, out any) error {
	provider, err := l.app.resolveAIProvider(ctx, &AuthContext{UserID: l.userID, Roles: l.roles, EffectiveTenantID: &l.tenantID}, l.tenantID)
	if err != nil {
		return err
	}
	messages := blueprint.LLMMessages(req)
	temperature, maxTokens, extra := blueprint.JSONCompletionOptions()
	resp, err := l.app.callLLMWithProviderOptions(ctx, provider, messages, temperature, maxTokens, extra)
	if err != nil {
		return err
	}
	content, ok := blueprint.LLMJSONContentFromAI(resp)
	if !ok {
		return orchestrator.EmptyLLMResponseError()
	}
	return json.Unmarshal([]byte(content), out)
}

func (s blueprintAgentStoreAdapter) createEditBlueprintSlotsProposal(ctx context.Context, req blueprint.Request, plan blueprint.ProposalPlan) (blueprint.ProposalRef, error) {
	editItems := blueprint.BuildEditProposalItems(plan.Items, req.Message, func(item blueprint.SlotEdit, instruction string) agentEditBlueprintSlotArgs {
		return agentEditBlueprintSlotArgs{SlotID: item.SlotID, Instruction: instruction, Before: slotPayloadFromSummary(item.Before), After: slotPayloadFromDraft(item.After)}
	}, func(slotID string) []string {
		return blueprintsmodule.BlueprintSlotEditWarnings(ctx, s.app.db, slotID)
	})
	items, previews := blueprint.SplitEditProposalArgs(editItems)
	moduleItems := make([]blueprintsmodule.AgentEditBlueprintSlotArgs, 0, len(items))
	for _, item := range items {
		moduleItems = append(moduleItems, toBlueprintModuleEditSlotArgs(item))
	}
	preview := blueprint.BuildEditProposalPreview(previews)
	return blueprint.EditSlotsProposal(ctx, blueprint.EditSlotsProposalInput[blueprintsmodule.AgentEditBlueprintSlotArgs]{Request: req, Plan: plan, Items: moduleItems, Preview: preview}, s.editSlotsProposalDeps())
}

func (s blueprintAgentStoreAdapter) editSlotsProposalDeps() blueprint.EditSlotsProposalDeps[blueprintsmodule.AgentEditBlueprintSlotArgs] {
	return blueprint.EditSlotsProposalDeps[blueprintsmodule.AgentEditBlueprintSlotArgs]{
		Workflow: func(items []blueprintsmodule.AgentEditBlueprintSlotArgs) string {
			workflow, _ := blueprintsmodule.EncodeAgentEditBlueprintSlotProposal(items)
			return workflow
		},
		Encode: func(items []blueprintsmodule.AgentEditBlueprintSlotArgs) ([]byte, error) {
			_, raw := blueprintsmodule.EncodeAgentEditBlueprintSlotProposal(items)
			return raw, nil
		},
		Persist: s.persistBlueprintProposal,
	}
}

func (s blueprintAgentStoreAdapter) persistBlueprintProposal(ctx context.Context, input blueprint.PersistProposalInput) (string, error) {
	return agentruntime.CreateProposal(ctx, agentruntime.NewSQLStore(s.app.db), agentruntime.NewCreateProposalInput(input.TenantID, input.UserID, input.SessionID, input.Workflow, input.Args, input.Preview))
}

func slotPayloadFromDraft(slot blueprint.SlotDraft) slotPayload {
	return slotPayloadFromBlueprintSource(blueprint.SlotPayloadSourceFromDraft(slot, textutil.StringPtrIfNotEmpty))
}

func slotPayloadSummary(slotID string, position int, payload slotPayload) blueprint.SlotSummary {
	return blueprint.SlotSummaryFromPayload(slotID, position, blueprintSourceFromSlotPayload(payload), orchestrator.StringPtrValue)
}

func slotPayloadFromSummary(slot blueprint.SlotSummary) slotPayload {
	return slotPayloadFromBlueprintSource(blueprint.SlotPayloadSourceFromSummary(slot, textutil.StringPtrIfNotEmpty))
}

func blueprintDraftFromSlotPayload(position int, payload slotPayload) blueprint.SlotDraft {
	return blueprint.SlotDraftFromPayload(position, blueprintSourceFromSlotPayload(payload), orchestrator.StringPtrValue)
}

func slotPayloadFromBlueprintSource(payload blueprint.SlotPayloadSource) slotPayload {
	return slotPayload{CapaianPembelajaran: payload.CapaianPembelajaran, ElemenCP: payload.ElemenCP, TujuanPembelajaran: payload.TujuanPembelajaran, MateriPokok: payload.MateriPokok, CognitiveLevel: payload.CognitiveLevel, Difficulty: payload.Difficulty, IndikatorSoal: payload.IndikatorSoal, QuestionType: payload.QuestionType, Points: payload.Points}
}

func blueprintSourceFromSlotPayload(payload slotPayload) blueprint.SlotPayloadSource {
	return blueprint.SlotPayloadSource{CapaianPembelajaran: payload.CapaianPembelajaran, ElemenCP: payload.ElemenCP, TujuanPembelajaran: payload.TujuanPembelajaran, MateriPokok: payload.MateriPokok, CognitiveLevel: payload.CognitiveLevel, Difficulty: payload.Difficulty, IndikatorSoal: payload.IndikatorSoal, QuestionType: payload.QuestionType, Points: payload.Points}
}
